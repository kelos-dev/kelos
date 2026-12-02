package consoleserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	kelos "github.com/kelos-dev/kelos/api/v1alpha2"
)

func stringPtr(value string) *string { return &value }

func TestApplyAgentConfigPatchAddsSkillToTheOnlyPlugin(t *testing.T) {
	spec := kelos.AgentConfigSpec{Plugins: []kelos.PluginSpec{{Name: "team", Skills: []kelos.SkillDefinition{{Name: "existing", Content: "x"}}}}}
	err := applyAgentConfigPatch(&spec, agentConfigPatch{Op: agentConfigOpUpsertSkill, Name: "triage", Description: "Sorts new issues", Body: "# Steps\nDo it.\n"})
	if err != nil {
		t.Fatal(err)
	}
	skills := spec.Plugins[0].Skills
	if len(skills) != 2 || skills[0].Name != "existing" || skills[0].Content != "x" {
		t.Fatalf("existing skills must be untouched: %+v", skills)
	}
	if want := "---\nname: triage\ndescription: Sorts new issues\n---\n# Steps\nDo it.\n"; skills[1].Content != want {
		t.Errorf("content = %q, want %q", skills[1].Content, want)
	}
}

func TestApplyAgentConfigPatchEditKeepsOtherFrontMatterAndFiles(t *testing.T) {
	spec := kelos.AgentConfigSpec{Plugins: []kelos.PluginSpec{{Name: "team", Skills: []kelos.SkillDefinition{{
		Name:    "review",
		Content: "---\nname: review\ndescription: >\n  old words\n  continue here\nallowed-tools: Read, Grep\n---\nOLD BODY",
		Files:   []kelos.SkillFile{{Path: "checklist.md", Content: "keep me"}},
	}}}}}
	err := applyAgentConfigPatch(&spec, agentConfigPatch{Op: agentConfigOpUpsertSkill, Name: "review", Description: "Reviews: a diff", Body: "NEW BODY"})
	if err != nil {
		t.Fatal(err)
	}
	skill := spec.Plugins[0].Skills[0]
	want := "---\nname: review\ndescription: \"Reviews: a diff\"\nallowed-tools: Read, Grep\n---\nNEW BODY"
	if skill.Content != want {
		t.Errorf("content = %q, want %q", skill.Content, want)
	}
	if len(skill.Files) != 1 || skill.Files[0].Content != "keep me" {
		t.Errorf("supporting files must survive an edit: %+v", skill.Files)
	}
	if got := consoleFrontMatterValue(skill.Content, "description"); got != "Reviews: a diff" {
		t.Errorf("the folded description must be replaced, not duplicated: %q", got)
	}
}

func TestApplyAgentConfigPatchSubagentToolsCanBeSetAndCleared(t *testing.T) {
	spec := kelos.AgentConfigSpec{Plugins: []kelos.PluginSpec{{Name: "team"}}}
	patch := agentConfigPatch{Op: agentConfigOpUpsertSubagnt, Name: "reviewer", Description: "Reviews work", Tools: "Read, Grep", Body: "Be strict."}
	if err := applyAgentConfigPatch(&spec, patch); err != nil {
		t.Fatal(err)
	}
	if got := consoleFrontMatterValue(spec.Plugins[0].Agents[0].Content, "tools"); got != "Read, Grep" {
		t.Fatalf("tools = %q", got)
	}
	patch.Tools = ""
	if err := applyAgentConfigPatch(&spec, patch); err != nil {
		t.Fatal(err)
	}
	content := spec.Plugins[0].Agents[0].Content
	if strings.Contains(content, "tools:") || len(spec.Plugins[0].Agents) != 1 {
		t.Errorf("clearing tools must remove the key and not duplicate the agent: %q", content)
	}
}

func TestApplyAgentConfigPatchRejectsBadInput(t *testing.T) {
	good := agentConfigPatch{Op: agentConfigOpUpsertSkill, Name: "ok", Description: "Does a thing", Body: "b"}
	for name, mutate := range map[string]func(*agentConfigPatch){
		"name with a slash":         func(p *agentConfigPatch) { p.Name = "../escape" },
		"empty name":                func(p *agentConfigPatch) { p.Name = "" },
		"missing description":       func(p *agentConfigPatch) { p.Description = "  " },
		"multi-line description":    func(p *agentConfigPatch) { p.Description = "one\ntwo" },
		"tools on a skill":          func(p *agentConfigPatch) { p.Tools = "Read" },
		"oversized body":            func(p *agentConfigPatch) { p.Body = strings.Repeat("x", maxEditableItemBytes+1) },
		"unknown operation":         func(p *agentConfigPatch) { p.Op = "explode" },
		"instructions without text": func(p *agentConfigPatch) { p.Op = agentConfigOpSetAgentsMD },
	} {
		t.Run(name, func(t *testing.T) {
			patch := good
			mutate(&patch)
			spec := kelos.AgentConfigSpec{AgentsMD: "keep"}
			if err := applyAgentConfigPatch(&spec, patch); err == nil {
				t.Errorf("expected an error")
			}
			if spec.AgentsMD != "keep" || len(spec.Plugins) != 0 {
				t.Errorf("a rejected edit must change nothing: %+v", spec)
			}
		})
	}
}

func TestApplyAgentConfigPatchPluginRules(t *testing.T) {
	empty := kelos.AgentConfigSpec{}
	if err := applyAgentConfigPatch(&empty, agentConfigPatch{Op: agentConfigOpUpsertSkill, Name: "a", Description: "d"}); err != nil {
		t.Fatal(err)
	}
	if len(empty.Plugins) != 1 || empty.Plugins[0].Name != defaultAgentConfigPlugin {
		t.Errorf("a config without plugins gets %q: %+v", defaultAgentConfigPlugin, empty.Plugins)
	}

	two := kelos.AgentConfigSpec{Plugins: []kelos.PluginSpec{{Name: "one"}, {Name: "two"}}}
	err := applyAgentConfigPatch(&two, agentConfigPatch{Op: agentConfigOpUpsertSkill, Name: "a", Description: "d"})
	if err == nil || !strings.Contains(err.Error(), "one, two") {
		t.Errorf("several plugins need an explicit choice that lists them, got %v", err)
	}
	if err := applyAgentConfigPatch(&two, agentConfigPatch{Op: agentConfigOpUpsertSkill, Plugin: "two", Name: "a", Description: "d"}); err != nil {
		t.Fatal(err)
	}
	if len(two.Plugins[0].Skills) != 0 || len(two.Plugins[1].Skills) != 1 {
		t.Errorf("the skill must land in the chosen plugin: %+v", two.Plugins)
	}
	if err := applyAgentConfigPatch(&two, agentConfigPatch{Op: agentConfigOpRemoveSkill, Name: "a"}); err != nil {
		t.Errorf("an item is found without naming its plugin when it exists in exactly one: %v", err)
	}
	if len(two.Plugins[1].Skills) != 0 {
		t.Errorf("skill not removed: %+v", two.Plugins[1])
	}
	if err := applyAgentConfigPatch(&two, agentConfigPatch{Op: agentConfigOpRemoveSkill, Name: "a"}); err == nil {
		t.Error("removing a missing skill must fail")
	}
}

func TestApplyAgentConfigPatchInstructions(t *testing.T) {
	spec := kelos.AgentConfigSpec{AgentsMD: "old"}
	if err := applyAgentConfigPatch(&spec, agentConfigPatch{Op: agentConfigOpSetAgentsMD, AgentsMD: stringPtr("new rules")}); err != nil || spec.AgentsMD != "new rules" {
		t.Fatalf("set: %v %q", err, spec.AgentsMD)
	}
	if err := applyAgentConfigPatch(&spec, agentConfigPatch{Op: agentConfigOpSetAgentsMD, AgentsMD: stringPtr("")}); err != nil || spec.AgentsMD != "" {
		t.Fatalf("an empty string clears the instructions: %v %q", err, spec.AgentsMD)
	}
}

func TestYAMLScalarQuotesOnlyWhenNeeded(t *testing.T) {
	for in, want := range map[string]string{
		"Read, Grep":       "Read, Grep",
		"Sorts new issues": "Sorts new issues",
		"a: b":             `"a: b"`,
		"yes":              `"yes"`,
		"3 steps":          `"3 steps"`,
		"- starts dash":    `"- starts dash"`,
		"# comment":        `"# comment"`,
		`say "hi"`:         `"say \"hi\""`,
	} {
		if got := yamlScalar(in); got != want {
			t.Errorf("yamlScalar(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestPatchAgentConfigThroughTheHandler(t *testing.T) {
	server := testServer(t)
	path := "/api/admin/agentconfigs/team-a/guide"

	response := adminRequest(server, http.MethodPatch, path, `{"op":"create","agentsMD":"Be kind."}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", response.Code, response.Body.String())
	}
	response = adminRequest(server, http.MethodPatch, path, `{"op":"create"}`)
	if response.Code != http.StatusConflict {
		t.Errorf("creating an existing config = %d, want 409", response.Code)
	}
	response = adminRequest(server, http.MethodPatch, "/api/admin/agentconfigs/team-a/Bad_Name", `{"op":"create"}`)
	if response.Code != http.StatusBadRequest {
		t.Errorf("a bad config name = %d, want 400", response.Code)
	}

	response = adminRequest(server, http.MethodPatch, path, `{"op":"upsertSkill","name":"triage","description":"Sorts new issues","body":"Steps."}`)
	if response.Code != http.StatusOK {
		t.Fatalf("upsert: %d %s", response.Code, response.Body.String())
	}
	var saved kelos.AgentConfig
	if err := server.client.Get(t.Context(), client.ObjectKey{Namespace: "team-a", Name: "guide"}, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Spec.AgentsMD != "Be kind." || len(saved.Spec.Plugins) != 1 || saved.Spec.Plugins[0].Skills[0].Name != "triage" {
		t.Errorf("saved spec = %+v", saved.Spec)
	}

	response = adminRequest(server, http.MethodPatch, path, `{"op":"upsertSkill","name":"","description":"x"}`)
	if response.Code != http.StatusBadRequest {
		t.Errorf("invalid item = %d, want 400", response.Code)
	}
	response = adminRequest(server, http.MethodPatch, "/api/admin/agentconfigs/team-a/missing", `{"op":"setInstructions","agentsMD":"x"}`)
	if response.Code != http.StatusNotFound {
		t.Errorf("a missing config = %d, want 404", response.Code)
	}
	response = adminRequest(server, http.MethodPatch, path, `{"op":"setInstructions","agentsMD":"x","unexpected":true}`)
	if response.Code != http.StatusBadRequest {
		t.Errorf("an unknown field = %d, want 400", response.Code)
	}
	response = adminRequest(server, http.MethodPatch, "/api/admin/workspaces/team-a/repo", `{"op":"create"}`)
	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("PATCH is only for agent configs, got %d", response.Code)
	}
}

func TestPatchAgentConfigRequiresUpdateAccess(t *testing.T) {
	server := oidcTestServer(t, reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
		a := review.Spec.ResourceAttributes
		review.Status.Allowed = a.Resource == "agentconfigs" && a.Verb == "get"
		return review, nil
	}))
	if err := server.client.Create(t.Context(), &kelos.AgentConfig{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "guide"}, Spec: kelos.AgentConfigSpec{AgentsMD: "keep"}}); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"op":"setInstructions","agentsMD":"hacked"}`, `{"op":"create"}`} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, oidcRequest(http.MethodPatch, "/api/admin/agentconfigs/team-a/guide", body))
		if response.Code != http.StatusForbidden {
			t.Errorf("%s = %d, want 403", body, response.Code)
		}
	}
	var saved kelos.AgentConfig
	if err := server.client.Get(t.Context(), client.ObjectKey{Namespace: "team-a", Name: "guide"}, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Spec.AgentsMD != "keep" {
		t.Errorf("a refused edit must not change the config: %q", saved.Spec.AgentsMD)
	}
}

func TestAgentConfigDetailReportsEditPermission(t *testing.T) {
	for _, allowUpdate := range []bool{true, false} {
		server := oidcTestServer(t, reviewFunc(func(_ context.Context, review *authorizationv1.SubjectAccessReview, _ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
			a := review.Spec.ResourceAttributes
			review.Status.Allowed = a.Resource == "agentconfigs" && (a.Verb == "get" || (a.Verb == "update" && allowUpdate))
			return review, nil
		}))
		if err := server.client.Create(t.Context(), &kelos.AgentConfig{ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "guide"}, Spec: kelos.AgentConfigSpec{Plugins: []kelos.PluginSpec{{Name: "t", Skills: []kelos.SkillDefinition{{Name: "s", Content: "---\nname: s\ndescription: Does it\n---\nbody"}}}}}}); err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		server.ServeHTTP(response, oidcRequest(http.MethodGet, "/api/resources/agentconfigs/team-a/guide", ""))
		if response.Code != http.StatusOK {
			t.Fatalf("detail: %d %s", response.Code, response.Body.String())
		}
		var detail consoleResourceDetail
		if err := json.Unmarshal(response.Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Config == nil || detail.Config.CanEdit != allowUpdate {
			t.Errorf("allowUpdate=%v: canEdit = %+v", allowUpdate, detail.Config)
		}
		skill := detail.Config.Skills[0]
		if !skill.Editable || skill.RawDescription != "Does it" || skill.Body != "body" {
			t.Errorf("an editable skill must carry its form prefill: %+v", skill)
		}
	}
}
