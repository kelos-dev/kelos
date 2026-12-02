const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

global.renderSessionAttentionCount = () => false;
global.scheduleCompletionRead = () => false;
global.updateConsoleLocation = () => {};

const application = fs.readFileSync(path.join(__dirname, '..', 'web', 'app.js'), 'utf8');

function applicationSlice(start, end) {
  const startIndex = application.indexOf(start);
  const endIndex = application.indexOf(end, startIndex);
  assert.notEqual(startIndex, -1, `${start} not found`);
  assert.notEqual(endIndex, -1, `${end} not found`);
  return application.slice(startIndex, endIndex);
}

vm.runInThisContext(applicationSlice('function errorMessage', 'function requireElements'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function resourceLocation', 'function updateConsoleLocation'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('const allResourceKind', 'async function loadResources'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function loadResources', 'async function refreshConsole'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function refreshConsole', 'async function openResourceDetail'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function resourceDetailTabs', 'const pendingCompletionReads'), {filename: 'app.js'});

vm.runInThisContext(applicationSlice('function addOption', 'function credentialTypeLabel'), {filename: 'app.js'});

vm.runInThisContext(applicationSlice('function renderSessions(', 'function createSessionListItem('), {filename: 'app.js'});

// Some tests below replace loadResources with a stub; keep the real one for the tests that need it.
const realLoadResources = global.loadResources;

function testViewsWithoutNamespace() {
  const element = () => ({children: [], textContent: '', replaceChildren(...items) { this.children = items; }, append(...items) { this.children.push(...items); }});
  global.document = {createElement: element};
  global.state = {namespace: '', sessions: [], resourceGroups: []};
  global.elements = {summaryGrid: element(), recentResources: element(), list: element()};
  global.syncSessionActionsMenu = () => {};
  try {
    assert.equal(createResourceTable([]).textContent, 'Select a namespace to view resources.');
    renderSessions();
    assert.equal(elements.list.children[0].textContent, 'Select a namespace to view Sessions.');
  } finally {
    delete global.document;
    delete global.syncSessionActionsMenu;
    delete global.state;
    delete global.elements;
  }
}

function testReturningToSessionsRefreshesCurrentRequest() {
  let updates = 0;
  let resizes = 0;
  const navigationButton = () => ({setAttribute() {}, removeAttribute() {}});
  global.state = {consoleView: 'overview', selected: {}, sessions: []};
  global.elements = {
    overviewView: {hidden: false},
    sessionsView: {hidden: true},
    agentsView: {hidden: true},
    statusBar: {hidden: false},
    resourcesView: {hidden: true},
    resourceDetailPanel: {hidden: true},
    adminView: {hidden: true},
    sessionSidebar: {hidden: true},
    overviewButton: navigationButton(),
    sessionsButton: navigationButton(),
    agentsButton: navigationButton(),
    runsButton: navigationButton(),
    automationButton: navigationButton(),
    resourcesButton: navigationButton(),
    resourceKind: {value: ''},
    adminButton: navigationButton(),
  };
  global.updateCurrentRequest = () => { updates++; };
  global.resizeComposer = () => {
    assert.equal(elements.sessionsView.hidden, false);
    resizes++;
  };
  global.updateJumpToLatest = () => {};
  global.setSidebarOpen = () => {};

  setConsoleView('sessions');

  assert.equal(elements.sessionsView.hidden, false);
  assert.equal(updates, 1);
  assert.equal(resizes, 1);
}

function testResourceInventorySupportsAllTypesAndSearch() {
  const collections = [
    {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
      {name: 'fix-console', phase: 'Running', message: 'Agent is working', createdAt: '2026-08-22T12:00:00Z'},
    ]},
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [
      {name: 'kelos', createdAt: '2026-08-21T12:00:00Z'},
    ]},
  ];

  const allEntries = resourceEntries(collections, allResourceKind);
  assert.equal(allEntries.length, 2);
  assert.equal(allEntries[0].item.name, 'fix-console');
  assert.deepEqual(resourceEntries(collections, 'tasks'), [
    {collection: collections[0], item: collections[0].items[0]},
  ]);
  assert.deepEqual(filterResourceEntries(allEntries, 'WORKING'), [allEntries[0]]);
  assert.deepEqual(filterResourceEntries(allEntries, 'workspace'), [allEntries[1]]);
  assert.deepEqual(filterResourceEntries(allEntries, 'missing'), []);
}

function testResourceTableLinks() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {},
    append(...children) { this.children.push(...children); },
    setAttribute() {},
    addEventListener(event, listener) { this.listeners[event] = listener; },
  });
  global.document = {createElement: element};
  global.state = {namespace: 'team-a'};
  const collection = {resource: 'tasks', kind: 'Task', label: 'Tasks'};
  const item = {namespace: 'team-a', name: 'build'};
  const table = createResourceTable([{collection, item}]);
  const link = table.children[1].children[0].children[0].children[0];
  assert.equal(link.tag, 'a');
  assert.equal(link.href, '/namespaces/team-a/resources/tasks/build');
  assert.equal(link.textContent, 'build');
  assert.equal(table.children[1].children[0].children[1].dataset.resource, 'tasks', 'The Kind cell carries its resource type, which drives the group colour');
  let prevented = false;
  link.listeners.click({button: 0, ctrlKey: true, preventDefault() { prevented = true; }});
  assert.equal(prevented, false, 'Modified clicks must keep native link behavior');
  const openDetail = global.openResourceDetail;
  let opened;
  global.openResourceDetail = (collection, item) => { opened = {collection, item}; };
  try {
    link.listeners.click({button: 0, preventDefault() { prevented = true; }});
    assert.equal(prevented, true);
    assert.deepEqual(opened, {collection, item});
  } finally {
    global.openResourceDetail = openDetail;
    delete global.document;
  }
}

function testResourceTableShowsFriendlyTitleAndDetail() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {},
    append(...children) { this.children.push(...children); },
    setAttribute() {},
    addEventListener(event, listener) { this.listeners[event] = listener; },
  });
  global.document = {createElement: element};
  global.state = {namespace: 'default'};
  try {
    const collection = {resource: 'taskrecords', kind: 'TaskRecord', label: 'Task records'};
    const uid = '96bfd2b8-fd7b-4786-9aea-1d25d75f4b58';
    const item = {namespace: 'default', name: uid, title: 'aidlc-25', detail: 'aidlc · 1m 53s · $0.17', phase: 'Succeeded'};
    const table = createResourceTable([{collection, item}]);
    const nameCell = table.children[1].children[0].children[0];
    const [link, detail] = nameCell.children;
    assert.equal(link.textContent, 'aidlc-25', 'The row must show the friendly title, not the UID');
    assert.equal(link.title, uid, 'The raw name stays available as a tooltip');
    assert.equal(link.href, `/namespaces/default/resources/taskrecords/${uid}`, 'The link still addresses the real resource name');
    assert.equal(detail.className, 'resource-row-detail');
    assert.equal(detail.textContent, 'aidlc · 1m 53s · $0.17');

    const plain = createResourceTable([{collection: {resource: 'tasks', kind: 'Task', label: 'Tasks'}, item: {namespace: 'default', name: 'build'}}]);
    const plainCell = plain.children[1].children[0].children[0];
    assert.equal(plainCell.children.length, 1, 'Resources without a title or detail render exactly as before');
    assert.equal(plainCell.children[0].textContent, 'build');
    assert.equal(plainCell.children[0].title, undefined);

    const entries = [{collection, item}];
    assert.equal(filterResourceEntries(entries, 'aidlc-25').length, 1, 'Search must match the title');
    assert.equal(filterResourceEntries(entries, 'aidlc-review').length, 0);
    assert.equal(filterResourceEntries(entries, '$0.17').length, 1, 'Search must match the detail');
  } finally {
    delete global.document;
  }
}

function testConsoleNavShortcutsHighlightTheirKind() {
  const button = () => ({current: false, setAttribute(name) { if (name === 'aria-current') this.current = true; }, removeAttribute(name) { if (name === 'aria-current') this.current = false; }});
  global.elements = {
    overviewButton: button(), sessionsButton: button(), agentsButton: button(), runsButton: button(), automationButton: button(),
    resourcesButton: button(), adminButton: button(), resourceKind: {value: ''},
  };
  const current = () => Object.entries(elements).filter(([, value]) => value.current).map(([name]) => name);

  global.state = {consoleView: 'overview'};
  syncConsoleNav();
  assert.deepEqual(current(), ['overviewButton']);

  global.state = {consoleView: 'resources'};
  elements.resourceKind.value = 'taskrecords';
  syncConsoleNav();
  assert.deepEqual(current(), ['runsButton'], 'Task records belong to Runs, not to Resources');

  elements.resourceKind.value = 'taskspawners';
  syncConsoleNav();
  assert.deepEqual(current(), ['automationButton']);

  elements.resourceKind.value = 'workspaces';
  syncConsoleNav();
  assert.deepEqual(current(), ['resourcesButton']);

  global.state = {consoleView: 'resource'};
  elements.resourceKind.value = 'taskrecords';
  syncConsoleNav();
  assert.deepEqual(current(), ['resourcesButton'], 'An open resource keeps the general Resources entry highlighted');

  global.state = {consoleView: 'agents'};
  elements.resourceKind.value = 'taskrecords';
  syncConsoleNav();
  assert.deepEqual(current(), ['agentsButton'], 'The Agents page has its own highlight');

  global.state = {consoleView: 'admin'};
  syncConsoleNav();
  assert.deepEqual(current(), ['adminButton']);
}

function testRunningNowListsOnlyActiveTasks() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {}, className: '', textContent: '',
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    addEventListener(event, listener) { this.listeners[event] = listener; },
  });
  global.document = {createElement: element};
  global.state = {namespace: 'default'};
  global.formatSessionRecency = () => '4m';
  global.elements = {runningNowList: element('div'), runningNowSummary: element('p')};
  try {
    const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
      {namespace: 'default', name: 'aidlc-review-26', phase: 'Pending', createdAt: '2026-12-01T10:05:00Z', title: '#26 export usage as CSV', detail: 'AI-DLC reviewer'},
      {namespace: 'default', name: 'aidlc-25', phase: 'Running', createdAt: '2026-12-01T10:00:00Z', title: '#25 per-tenant API usage metering', detail: 'AI-DLC author'},
      {namespace: 'default', name: 'finished', phase: 'Succeeded', createdAt: '2026-12-01T09:00:00Z'},
      {namespace: 'default', name: 'blocked', phase: 'Waiting', createdAt: '2026-12-01T09:30:00Z'},
    ]};
    const records = {resource: 'taskrecords', kind: 'TaskRecord', label: 'Task records', items: [{namespace: 'default', name: 'uid', phase: 'Running'}]};

    renderRunningNow([records, tasks]);
    const rows = elements.runningNowList.children;
    assert.equal(rows.length, 2, 'Only Pending and Running Tasks are listed; records, finished and waiting Tasks are not');
    const [dot, text, meta] = rows[0].children;
    assert.equal(rows[0].href, '/namespaces/default/resources/tasks/aidlc-25', 'The oldest active Task comes first and links to the Task');
    assert.equal(dot.dataset.state, 'running');
    assert.equal(text.children[0].textContent, '#25 per-tenant API usage metering');
    assert.equal(text.children[1].textContent, 'AI-DLC author · aidlc-25');
    assert.equal(meta.textContent, 'Running · 4m');
    assert.equal(rows[1].children[2].textContent, 'Starting · 4m');
    assert.equal(elements.runningNowSummary.textContent, '1 running · 1 starting');

    const plain = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [{namespace: 'default', name: 'build', phase: 'Running', createdAt: '2026-12-01T10:00:00Z'}]};
    renderRunningNow([plain]);
    assert.equal(elements.runningNowList.children[0].children[1].children[0].textContent, 'build', 'A Task without annotations shows its own name');
    assert.equal(elements.runningNowList.children[0].children[1].children[1].textContent, '');

    renderRunningNow([{...tasks, items: tasks.items.slice(2)}]);
    assert.equal(elements.runningNowList.children.length, 0);
    assert.equal(elements.runningNowSummary.textContent, 'Nothing is running right now. Finished runs are listed under Runs.');

    global.state = {namespace: ''};
    renderRunningNow([]);
    assert.equal(elements.runningNowSummary.textContent, 'Select a namespace to see active runs.');
  } finally {
    delete global.document;
    delete global.state;
    delete global.elements;
    delete global.formatSessionRecency;
  }
}

function testAgentConfigViewShowsStructuredSectionsAndHints() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {}, attributes: {}, className: '', textContent: '', hidden: false,
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    addEventListener(event, listener) { this.listeners[event] = listener; },
    setAttribute(name, value) { this.attributes[name] = value; },
  });
  global.document = {createElement: element};
  global.elements = {resourceDetailConfig: element('div')};
  global.state = {
    resourceGroups: [{name: 'Automation', resources: [{resource: 'taskspawners', kind: 'TaskSpawner', label: 'Task spawners', items: [{namespace: 'default', name: 'aidlc'}]}]}],
    resourceDetailConfig: null,
  };
  const agentconfigs = {resource: 'agentconfigs', kind: 'AgentConfig', label: 'Agent configs'};
  const headings = () => elements.resourceDetailConfig.children.slice(1).map(section => section.children[0].children[0].textContent);
  try {
    state.resourceDetailConfig = {
      instructions: '## Conductor\nDo the thing.',
      skills: [{plugin: 'team', name: 'aidlc-requirements', description: 'Turns the issue into requirements', files: 1, bytes: 2048}],
      agents: [{plugin: 'team', name: 'reviewer', description: '', tools: 'Read, Grep'}],
      mcpServers: [{name: 'docs', type: 'http'}],
      packages: ['owner/repo (lint)'],
    };
    const incoming = [{source: {resource: 'taskspawners', kind: 'TaskSpawner', name: 'aidlc'}, relationship: 'uses'}];
    renderResourceDetailConfig(agentconfigs, incoming);
    const container = elements.resourceDetailConfig;
    assert.equal(container.hidden, false);
    assert.deepEqual(headings(), ['Used by', 'Instructions', 'Skills', 'Subagents', 'MCP servers', 'Skill packages']);
    assert.equal(container.children[0].children[0].textContent, 'What is an agent config?');

    const usedBy = container.children[1];
    assert.equal(usedBy.children[2].children[0].textContent, 'TaskSpawner/aidlc · uses', 'Used by lists the resources that attach this config, together in one row');
    const instructions = container.children[2].children[2];
    assert.equal(instructions.tag, 'details');
    assert.equal(instructions.children[0].textContent, 'Show instructions · 26 B · Conductor');
    const skillCard = container.children[3].children[2].children[0];
    assert.equal(skillCard.children[0].children[0].textContent, 'aidlc-requirements');
    assert.equal(skillCard.children[1].textContent, 'Turns the issue into requirements');
    assert.equal(skillCard.children[2].textContent, '1 supporting file · 2.0 KB');
    const agentCard = container.children[4].children[2].children[0];
    assert.match(agentCard.children[1].textContent, /^No description\./, 'A missing description is called out so people can fix it');
    assert.equal(agentCard.children[2].textContent, 'Tools: Read, Grep');
    assert.equal(container.children[3].children.length, 3, 'A short list gets no filter box');

    state.resourceDetailConfig = {skills: [], agents: [], mcpServers: [], packages: []};
    renderResourceDetailConfig(agentconfigs, []);
    assert.deepEqual(headings(), ['Used by', 'Instructions', 'Skills', 'Subagents']);
    const texts = elements.resourceDetailConfig.children.slice(1).map(section => section.children[2].textContent);
    assert.match(texts[0], /^Nothing uses this config yet/);
    assert.match(texts[1], /^No standing instructions/);
    assert.match(texts[2], /^No skills yet/);
    assert.match(texts[3], /^No subagents yet/);

    state.resourceDetailConfig = {
      skills: Array.from({length: 8}, (_, index) => ({name: `skill-${index}`, description: index === 3 ? 'handles billing' : 'generic'})),
      agents: [], mcpServers: [], packages: [],
    };
    renderResourceDetailConfig(agentconfigs, []);
    const section = elements.resourceDetailConfig.children[3];
    const [filter, list] = [section.children[2], section.children[3]];
    assert.equal(filter.type, 'search', 'More than six items get a filter box');
    filter.value = 'billing';
    filter.listeners.input();
    assert.deepEqual(list.children.map(card => card.hidden), [true, true, true, false, true, true, true, true]);
    filter.value = '';
    filter.listeners.input();
    assert.equal(list.children.some(card => card.hidden), false);

    renderResourceDetailConfig({resource: 'tasks', kind: 'Task', label: 'Tasks'}, []);
    assert.equal(elements.resourceDetailConfig.hidden, true, 'Other kinds do not show the agent config view');
    assert.equal(elements.resourceDetailConfig.children.length, 0);
  } finally {
    delete global.document;
    delete global.elements;
    delete global.state;
  }
}

const configEditorGlobals = ['document', 'elements', 'api', 'showToast', 'window', 'loadResources', 'openResourceDetail', 'loadAdmin', 'state'];
let configEditorSaved = null;

function configEditorSetup() {
  // The editor replaces real app functions with stubs; remember them so teardown can restore them.
  configEditorSaved = Object.fromEntries(configEditorGlobals.map(name => [name, global[name]]));
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {}, attributes: {}, className: '', textContent: '', value: '', hidden: false, disabled: false, open: false,
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    addEventListener(event, listener) { this.listeners[event] = listener; },
    setAttribute(name, value) { this.attributes[name] = value; },
    showModal() { this.open = true; },
    close() { this.open = false; },
    focus() {},
  });
  global.document = {createElement: element};
  global.elements = Object.fromEntries([
    'resourceDetailConfig', 'configDialog', 'configDialogTitle', 'configDialogDescription', 'configNameField', 'configName', 'configNameHelp',
    'configPluginField', 'configPlugin', 'configDescriptionField', 'configDescription', 'configToolsField', 'configTools',
    'configBodyLabel', 'configBody', 'configBodyHelp', 'configDialogError', 'configSave',
  ].map(key => [key, element(key)]));
  const calls = [];
  global.api = async (path, options) => { calls.push({path, ...options, body: JSON.parse(options.body)}); return {}; };
  global.showToast = () => {};
  global.window = {confirm: () => true};
  global.loadResources = async () => {};
  global.openResourceDetail = async () => {};
  global.loadAdmin = async () => {};
  const agentconfigs = {resource: 'agentconfigs', kind: 'AgentConfig', label: 'Agent configs', items: [{namespace: 'default', name: 'guide'}]};
  global.state = {
    namespace: 'default', consoleView: 'resource', resourceGroups: [{name: 'Configuration', resources: [agentconfigs]}],
    resourceDetail: {collection: agentconfigs, item: {namespace: 'default', name: 'guide'}},
    resourceDetailConfig: {canEdit: true, plugins: ['team'], instructions: 'old rules', skills: [], agents: [], mcpServers: [], packages: []},
    configEditing: null, configSaving: false,
  };
  return {calls, agentconfigs};
}

function configEditorTeardown() {
  for (const name of configEditorGlobals) {
    if (configEditorSaved[name] === undefined) delete global[name];
    else global[name] = configEditorSaved[name];
  }
  configEditorSaved = null;
}

async function testAgentConfigEditorSendsExactRequests() {
  const {calls} = configEditorSetup();
  const path = '/api/admin/agentconfigs/default/guide';
  try {
    // Add a skill to a config with a single plugin: no plugin choice is asked.
    openConfigDialog('skill');
    assert.equal(elements.configDialog.open, true);
    assert.equal(elements.configDialogTitle.textContent, 'Add a skill');
    assert.deepEqual([elements.configNameField.hidden, elements.configDescriptionField.hidden, elements.configToolsField.hidden, elements.configPluginField.hidden], [false, false, true, true]);
    elements.configName.value = 'triage';
    elements.configDescription.value = '  Sorts new issues  ';
    elements.configBody.value = 'Steps.';
    await saveConfigDialog();
    assert.deepEqual(calls.pop(), {path, method: 'PATCH', body: {op: 'upsertSkill', name: 'triage', description: 'Sorts new issues', body: 'Steps.'}});
    assert.equal(elements.configDialog.open, false, 'The dialog closes after a successful save');

    // Invalid input is refused before anything is sent.
    openConfigDialog('skill');
    elements.configName.value = '../escape';
    elements.configDescription.value = 'x';
    await saveConfigDialog();
    assert.equal(calls.length, 0);
    assert.match(elements.configDialogError.textContent, /^Use letters, digits/);
    elements.configName.value = 'ok-name';
    elements.configDescription.value = '   ';
    await saveConfigDialog();
    assert.equal(calls.length, 0);
    assert.match(elements.configDialogError.textContent, /^Say in one line when/, 'A description is required');
    elements.configDialog.close();

    // With several plugins the person picks where a new item goes.
    state.resourceDetailConfig.plugins = ['alpha', 'beta'];
    openConfigDialog('agent');
    assert.equal(elements.configPluginField.hidden, false);
    assert.deepEqual(elements.configPlugin.children.map(option => option.value), ['alpha', 'beta']);
    assert.equal(elements.configToolsField.hidden, false);
    elements.configName.value = 'reviewer';
    elements.configDescription.value = 'Reviews work';
    elements.configTools.value = 'Read, Grep';
    elements.configBody.value = 'Be strict.';
    elements.configPlugin.value = 'beta';
    await saveConfigDialog();
    assert.deepEqual(calls.pop().body, {op: 'upsertAgent', name: 'reviewer', description: 'Reviews work', body: 'Be strict.', tools: 'Read, Grep', plugin: 'beta'});

    // Editing keeps the item's name and plugin and prefills the form.
    const item = {name: 'reviewer', plugin: 'alpha', rawDescription: 'Reviews work', tools: 'Read', body: 'Be strict.', editable: true};
    openConfigDialog('agent', item);
    assert.equal(elements.configDialogTitle.textContent, 'Edit subagent reviewer');
    assert.equal(elements.configName.disabled, true, 'A name cannot be changed');
    assert.equal(elements.configPluginField.hidden, true);
    assert.deepEqual([elements.configName.value, elements.configDescription.value, elements.configTools.value, elements.configBody.value], ['reviewer', 'Reviews work', 'Read', 'Be strict.']);
    elements.configTools.value = '';
    await saveConfigDialog();
    assert.deepEqual(calls.pop().body, {op: 'upsertAgent', name: 'reviewer', description: 'Reviews work', body: 'Be strict.', tools: '', plugin: 'alpha'}, 'Clearing the tools field is sent so the key can be removed');

    // Instructions: prefilled, and an empty box clears them.
    openConfigDialog('instructions');
    assert.deepEqual([elements.configNameField.hidden, elements.configDescriptionField.hidden], [true, true]);
    assert.equal(elements.configBody.value, 'old rules');
    elements.configBody.value = '';
    await saveConfigDialog();
    assert.deepEqual(calls.pop(), {path, method: 'PATCH', body: {op: 'setInstructions', agentsMD: ''}});

    // A new config is created under the chosen name.
    state.resourceDetail = null;
    openConfigDialog('create');
    elements.configName.value = 'Bad Name';
    await saveConfigDialog();
    assert.equal(calls.length, 0);
    assert.match(elements.configDialogError.textContent, /^Use lowercase letters/);
    elements.configName.value = 'team-config';
    elements.configBody.value = 'Be kind.';
    await saveConfigDialog();
    assert.deepEqual(calls.pop(), {path: '/api/admin/agentconfigs/default/team-config', method: 'PATCH', body: {op: 'create', agentsMD: 'Be kind.'}});
  } finally {
    configEditorTeardown();
  }
}

async function testAgentConfigEditorKeepsTheDialogOpenOnErrorAndRemovesOnConfirm() {
  const {calls} = configEditorSetup();
  try {
    global.api = async () => { throw new Error('metadata.annotations: Too long'); };
    openConfigDialog('instructions');
    elements.configBody.value = 'x';
    await saveConfigDialog();
    assert.equal(elements.configDialog.open, true, 'A failed save keeps the dialog and the text');
    assert.equal(elements.configDialogError.textContent, 'metadata.annotations: Too long');
    assert.equal(elements.configDialogError.hidden, false);
    assert.equal(elements.configSave.disabled, false, 'The person can fix it and save again');
    assert.equal(state.configSaving, false);

    global.api = async (path, options) => { calls.push({path, ...options, body: JSON.parse(options.body)}); return {}; };
    const item = {name: 'triage', plugin: 'team', editable: true};
    global.window.confirm = () => false;
    await removeConfigItem('skill', item);
    assert.equal(calls.length, 0, 'Nothing is removed unless the person confirms');
    global.window.confirm = message => { assert.match(message, /Remove skill triage from guide/); return true; };
    await removeConfigItem('skill', item);
    assert.deepEqual(calls.pop(), {path: '/api/admin/agentconfigs/default/guide', method: 'PATCH', body: {op: 'removeSkill', name: 'triage', plugin: 'team'}});
    global.window.confirm = message => { assert.match(message, /^Remove subagent reviewer from guide\?/); return true; };
    await removeConfigItem('agent', {name: 'reviewer'});
    assert.deepEqual(calls.pop().body, {op: 'removeAgent', name: 'reviewer'});
  } finally {
    configEditorTeardown();
  }
}

function testAgentConfigViewShowsActionsOnlyToEditors() {
  const {agentconfigs} = configEditorSetup();
  try {
    const cardActions = card => card.children.find(child => child.className === 'config-card-actions');
    const config = {
      canEdit: true, plugins: ['team'], instructions: 'rules',
      skills: [{name: 'small', plugin: 'team', description: 'd', editable: true}, {name: 'huge', plugin: 'team', description: 'd', editable: false}],
      agents: [], mcpServers: [{name: 'docs', type: 'http'}], packages: [],
    };
    state.resourceDetailConfig = config;
    renderResourceDetailConfig(agentconfigs, []);
    const toolbar = elements.resourceDetailConfig.children[1];
    assert.equal(toolbar.className, 'config-toolbar', 'Editors get a toolbar at the top of the page');
    assert.deepEqual(toolbar.children.slice(1).map(button => button.textContent), ['Add skill', 'Add subagent', 'Edit instructions']);
    const sections = elements.resourceDetailConfig.children.slice(2);
    const headActions = section => (section.children[0].children[1]?.children || []).map(button => button.textContent);
    assert.deepEqual(sections.map(headActions), [[], ['Edit'], ['Add skill'], ['Add subagent'], []]);
    const [small, huge] = sections[2].children[2].children;
    assert.equal(small.children[0].children[0].tag, 'button', 'An editable skill name opens its editor');
    assert.equal(small.dataset.editable, 'true');
    assert.equal(huge.children[0].children[0].tag, 'strong', 'A skill that is too large to edit here is plain text');
    assert.deepEqual(cardActions(small).children.map(child => child.textContent), ['Edit', 'Remove']);
    assert.equal(cardActions(huge).children[0].textContent, 'Too large to edit here. Use the YAML tab.', 'A large item is never opened in a form that could cut it');
    assert.deepEqual(cardActions(huge).children.slice(1).map(child => child.textContent), ['Remove']);
    assert.equal(cardActions(sections[4].children[2].children[0]), undefined, 'MCP servers are not editable here');
    assert.equal(sections[3].children[2].textContent.startsWith('No subagents yet. Use Add subagent'), true);

    state.resourceDetailConfig = {...config, canEdit: false};
    renderResourceDetailConfig(agentconfigs, []);
    assert.equal(elements.resourceDetailConfig.children.some(child => child.className === 'config-toolbar'), false, 'No toolbar without permission');
    const readOnly = elements.resourceDetailConfig.children.slice(1);
    assert.deepEqual(readOnly.map(headActions), [[], [], [], [], []], 'People without update permission see no editing actions');
    assert.equal(cardActions(readOnly[2].children[2].children[0]), undefined);
    assert.match(readOnly[3].children[2].textContent, /^No subagents yet\. They are added under spec\.plugins/);

    state.resourceDetailConfig = {...config, canEdit: true, instructionsTruncated: true};
    renderResourceDetailConfig(agentconfigs, []);
    assert.deepEqual(elements.resourceDetailConfig.children[1].children.slice(1).map(button => button.textContent), ['Add skill', 'Add subagent'], 'Truncated instructions are not offered for editing');
    assert.deepEqual(headActions(elements.resourceDetailConfig.children[3]), [], 'Truncated instructions cannot be edited without losing text');
  } finally {
    configEditorTeardown();
  }
}

function testResourcesEntryClearsTheRunsAndAutomationShortcuts() {
  const saved = {setConsoleView: global.setConsoleView, selectResourceKind: global.selectResourceKind, elements: global.elements};
  const calls = [];
  global.setConsoleView = view => calls.push(`view:${view}`);
  global.selectResourceKind = kind => calls.push(`kind:${kind}`);
  global.elements = {resourceKind: {value: ''}, resourceGroupBy: {value: ''}};
  try {
    for (const shortcut of ['taskrecords', 'taskspawners']) {
      calls.length = 0;
      elements.resourceKind.value = shortcut;
      elements.resourceGroupBy.value = 'issue';
      showResourcesEntry();
      assert.deepEqual(calls, ['view:resources', `kind:${allResourceKind}`], `Resources must reset the ${shortcut} shortcut, or the click appears to do nothing`);
      assert.equal(elements.resourceGroupBy.value, '', 'Grouping by issue makes no sense for every kind, so Resources clears it');
    }
    for (const kind of ['workspaces', allResourceKind, '']) {
      calls.length = 0;
      elements.resourceKind.value = kind;
      showResourcesEntry();
      assert.deepEqual(calls, ['view:resources'], `A deliberate choice of "${kind}" is kept`);
    }
  } finally {
    global.setConsoleView = saved.setConsoleView;
    global.selectResourceKind = saved.selectResourceKind;
    global.elements = saved.elements;
    if (global.elements === undefined) delete global.elements;
  }
}

function testAgentsLocationRecognizesOnlyTheAgentsPage() {
  assert.deepEqual(agentsLocation('/namespaces/team-a/agents'), {namespace: 'team-a'});
  assert.deepEqual(agentsLocation('/namespaces/team-a/agents/'), {namespace: 'team-a'});
  for (const other of ['/namespaces/team-a/agents/guide', '/namespaces/Team_A/agents', '/namespaces/team-a/resources', '/agents', '/']) {
    assert.equal(agentsLocation(other), null, other);
  }
}

function agentsPageSetup() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {}, attributes: {}, className: '', textContent: '', hidden: false, open: false, href: '',
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    addEventListener(event, listener) { this.listeners[event] = listener; },
    setAttribute(name, value) { this.attributes[name] = value; },
  });
  const saved = Object.fromEntries(['document', 'elements', 'state', 'openConfigDialog', 'openResourceDetail', 'api', 'loadResources', 'loadAgentConfigs'].map(name => [name, global[name]]));
  global.document = {createElement: element};
  global.elements = {agentsList: element('div'), agentsStatus: element('p')};
  const agentconfigs = {resource: 'agentconfigs', kind: 'AgentConfig', label: 'Agent configs', items: [
    {namespace: 'default', name: 'zeta'}, {namespace: 'default', name: 'guide'},
  ]};
  global.state = {
    namespace: 'default', consoleView: 'agents', agentConfigs: [], agentConfigsGeneration: 0,
    resourceGroups: [{name: 'Configuration', resources: [agentconfigs]}],
    resourceRelationships: [{source: {resource: 'taskspawners', kind: 'TaskSpawner', name: 'aidlc'}, target: {resource: 'agentconfigs', kind: 'AgentConfig', name: 'guide'}, relationship: 'uses'}],
  };
  const restore = () => {
    for (const [name, value] of Object.entries(saved)) {
      if (value === undefined) delete global[name];
      else global[name] = value;
    }
  };
  return {agentconfigs, restore};
}

function testAgentsPageShowsEveryConfigWithItsSkillsAndSubagents() {
  const {restore} = agentsPageSetup();
  const names = panel => panel.children[0].children[1].children.map(button => button.textContent);
  try {
    const skill = index => ({name: `skill-${index}`, plugin: 'team', description: `does ${index}`, editable: true});
    const editable = {
      canEdit: true, plugins: ['team'], instructions: 'rules', skills: [skill(1), skill(2)], agents: [{name: 'reviewer', plugin: 'team', description: 'reviews', editable: true}],
      mcpServers: [], packages: [],
    };
    const readOnly = {canEdit: false, plugins: [], skills: Array.from({length: 9}, (_, index) => skill(index)), agents: [], mcpServers: [{name: 'docs', type: 'http'}], packages: []};
    state.agentConfigs = [{namespace: 'default', name: 'guide', view: editable}, {namespace: 'default', name: 'zeta', view: readOnly}];
    renderAgentsView();
    const [guide, zeta] = elements.agentsList.children;
    assert.equal(elements.agentsList.children.length, 2, 'Every config gets a panel');

    const head = guide.children[0];
    assert.equal(head.children[0].children[0].textContent, 'guide');
    assert.equal(head.children[0].children[0].href, '/namespaces/default/resources/agentconfigs/guide', 'The name links to the config page');
    assert.equal(head.children[0].children[1].textContent, '2 skills · 1 subagent · instructions 5 B · used by 1', 'Counts and who uses it are in the header');
    assert.deepEqual(names(guide), ['Add skill', 'Add subagent', 'Edit instructions', 'Open']);
    const [skills, subagents] = guide.children.slice(1);
    assert.equal(skills.children[0].textContent, 'Skills · 2');
    assert.equal(skills.open, true, 'A short list is open');
    assert.equal(skills.children[1].children[0].children.length, 2, 'Each skill is a row');
    assert.equal(subagents.children[0].textContent, 'Subagents · 1');

    assert.deepEqual(names(zeta), ['Open'], 'Without permission there are no editing buttons');
    assert.equal(zeta.children[0].children[0].children[1].textContent, '9 skills · 0 subagents · 1 MCP server · no instructions · used by 0');
    assert.equal(zeta.children[1].open, false, 'A long list starts collapsed so the page stays short');
    assert.equal(zeta.children[2].children[1].children[0].textContent, 'No subagents yet.');

    // The buttons edit that panel's own config, not whichever one is open elsewhere.
    const calls = [];
    global.openConfigDialog = (mode, item, target) => calls.push({mode, item: item?.name, target: target.name});
    head.children[1].children[0].listeners.click();
    head.children[1].children[1].listeners.click();
    head.children[1].children[2].listeners.click();
    skills.children[1].children[0].children[0].children[0].children[0].listeners.click();
    assert.deepEqual(calls, [
      {mode: 'skill', item: undefined, target: 'guide'}, {mode: 'agent', item: undefined, target: 'guide'},
      {mode: 'instructions', item: undefined, target: 'guide'}, {mode: 'skill', item: 'skill-1', target: 'guide'},
    ]);

    state.agentConfigs = [];
    renderAgentsView();
    assert.match(elements.agentsList.children[0].textContent, /^No agent configs in this namespace yet/);
    state.namespace = '';
    renderAgentsView();
    assert.equal(elements.agentsList.children.length, 0);
  } finally {
    restore();
  }
}

async function testLoadAgentConfigsFetchesEachConfigAndHandlesFailure() {
  const {restore} = agentsPageSetup();
  try {
    const paths = [];
    global.api = async path => {
      paths.push(path);
      return path.endsWith('/zeta') ? {config: {canEdit: true, plugins: [], skills: [], agents: [], mcpServers: [], packages: []}} : {kind: 'AgentConfig'};
    };
    await loadAgentConfigs();
    assert.deepEqual(paths.sort(), ['/api/resources/agentconfigs/default/guide', '/api/resources/agentconfigs/default/zeta']);
    assert.deepEqual(state.agentConfigs.map(entry => entry.name), ['zeta'], 'A detail without the structured view is skipped');
    assert.equal(elements.agentsStatus.hidden, true);
    assert.equal(elements.agentsList.children.length, 1);

    global.api = async () => { throw new Error('forbidden'); };
    await loadAgentConfigs();
    assert.equal(elements.agentsStatus.hidden, false);
    assert.equal(elements.agentsStatus.textContent, 'Unable to load agent configs: forbidden');
    assert.equal(state.agentConfigs.length, 0, 'A failed load never shows stale configs');

    // A slow older request must not overwrite a newer one.
    let release;
    global.api = path => path.endsWith('/zeta')
      ? new Promise(resolve => { release = () => resolve({config: {plugins: [], skills: [{name: 'stale'}], agents: [], mcpServers: [], packages: []}}); })
      : Promise.resolve({kind: 'AgentConfig'});
    const slow = loadAgentConfigs();
    global.api = async () => ({config: {plugins: [], skills: [{name: 'fresh'}], agents: [], mcpServers: [], packages: []}});
    await loadAgentConfigs();
    release();
    await slow;
    assert.equal(state.agentConfigs[0].view.skills[0].name, 'fresh', 'The latest load wins');

    state.namespace = '';
    await loadAgentConfigs();
    assert.equal(elements.agentsStatus.textContent, 'Select a namespace to see its agent configs.');
  } finally {
    restore();
  }
}

async function testEditorWorksOnAnyConfigAndRefreshesTheAgentsPage() {
  const {calls} = configEditorSetup();
  const reloads = [];
  const opened = [];
  try {
    global.loadAgentConfigs = async () => { reloads.push('agents'); };
    global.openResourceDetail = async () => { opened.push('detail'); };
    // The config open on a detail page is "guide"; the Agents page edits another one.
    const target = {namespace: 'team-b', name: 'other', view: {canEdit: true, plugins: ['alpha', 'beta'], instructions: '', skills: [], agents: [], mcpServers: [], packages: []}};
    state.consoleView = 'agents';
    openConfigDialog('skill', undefined, target);
    assert.equal(elements.configPluginField.hidden, false, 'The target config decides whether a plugin must be chosen');
    assert.deepEqual(elements.configPlugin.children.map(option => option.value), ['alpha', 'beta']);
    elements.configName.value = 'triage';
    elements.configDescription.value = 'Sorts issues';
    elements.configPlugin.value = 'beta';
    await saveConfigDialog();
    const call = calls.pop();
    assert.equal(call.path, '/api/admin/agentconfigs/team-b/other', 'The request goes to the target config');
    assert.deepEqual(call.body, {op: 'upsertSkill', name: 'triage', description: 'Sorts issues', body: '', plugin: 'beta'});
    assert.deepEqual([reloads, opened], [['agents'], []], 'On the Agents page the list reloads and no detail page opens');

    global.window.confirm = () => true;
    await removeConfigItem('agent', {name: 'reviewer', plugin: 'alpha'}, target);
    assert.equal(calls.pop().path, '/api/admin/agentconfigs/team-b/other');
    assert.deepEqual(reloads, ['agents', 'agents']);

    state.consoleView = 'resource';
    openConfigDialog('instructions', undefined, undefined);
    assert.equal(state.configEditing.configName, 'guide', 'Without a target the config on the detail page is used');
  } finally {
    delete global.loadAgentConfigs;
    configEditorTeardown();
  }
}

function testStatusChipsFilterAndFollowTheSearch() {
  setupResourceInspector();
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
    {namespace: 'default', name: 'a', phase: 'Running', createdAt: '2026-11-03T00:00:00Z'},
    {namespace: 'default', name: 'b', phase: 'Failed', createdAt: '2026-11-02T00:00:00Z'},
    {namespace: 'default', name: 'c', phase: 'Failed', createdAt: '2026-11-01T00:00:00Z'},
  ]};
  const budgets = {resource: 'taskbudgets', kind: 'TaskBudget', label: 'Task budgets', items: []};
  state.resourceGroups = [{name: 'Workloads', resources: [tasks]}, {name: 'Capacity', resources: [budgets]}];
  elements.resourceKind.value = allResourceKind;
  renderResources();
  const chips = () => elements.resourceStatusChips.children.map(chip => `${chip.children[0].textContent} ${chip.children[1].textContent}${chip.attributes['aria-pressed'] === 'true' ? '*' : ''}`);
  const rows = () => elements.resourceList.querySelectorAll('tbody')[0].children.length;
  assert.deepEqual(chips(), ['All 3*', 'Failed 2', 'Running 1'], 'One chip per status with its count, All selected');
  assert.equal(elements.resourceStatusChips.children[1].dataset.state, 'failed', 'The status drives the chip colour');

  elements.resourceStatusChips.children[1].handlers.click();
  assert.equal(elements.resourceStatus.value, 'Failed', 'A chip drives the same Status filter as the drop-down');
  assert.deepEqual(chips(), ['All 3', 'Failed 2*', 'Running 1'], 'Counts stay visible for the other statuses');
  assert.equal(rows(), 2);

  elements.resourceSearch.value = 'b';
  renderResources();
  assert.deepEqual(chips(), ['All 1', 'Failed 1*'], 'Counts follow the search box, and a status with no match drops out');
  assert.equal(rows(), 1);

  elements.resourceStatusChips.children[0].handlers.click();
  assert.equal(elements.resourceStatus.value, '', 'All clears the status filter');

  elements.resourceSearch.value = 'no-such-resource';
  renderResources();
  assert.deepEqual(chips(), [], 'With nothing to filter there are no chips');

  // The type rail marks empty kinds so they can be dimmed.
  renderResourceTypeNavigation();
  const buttons = elements.resourceTypeList.children.flatMap(child => child.tagName === 'section' ? child.children : [child]).filter(child => child.dataset?.resource);
  assert.deepEqual(buttons.map(button => [button.dataset.resource, button.dataset.empty]), [[allResourceKind, 'false'], ['tasks', 'false'], ['taskbudgets', 'true']]);
}

function testResourcesCanBeGroupedWithTotals() {
  setupResourceInspector();
  global.formatSessionRecency = () => '5m ago';
  state.resourceGroupOpen = new Map();
  const record = (name, task, spawner, phase, createdAt, costUSD) => ({namespace: 'default', name, task, spawner, phase, createdAt, costUSD});
  const records = {resource: 'taskrecords', kind: 'TaskRecord', label: 'Task records', items: [
    record('r1', 'aidlc-25', 'aidlc', 'Succeeded', '2026-12-01T10:00:00Z', 0.5),
    record('r2', 'aidlc-25', 'aidlc', 'Succeeded', '2026-12-01T11:00:00Z', 0.25),
    record('r3', 'aidlc-review-25', 'aidlc-review', 'Failed', '2026-12-01T12:00:00Z', 0.1),
    record('r4', 'aidlc-23', 'aidlc', 'Succeeded', '2026-11-30T09:00:00Z', 0),
    record('r5', 'hello', '', 'Succeeded', '2026-11-29T09:00:00Z', 0),
  ]};
  state.resourceGroups = [{name: 'Workloads', resources: [records]}];
  elements.resourceKind.value = 'taskrecords';
  const groups = () => elements.resourceList.querySelectorAll('details');
  const titles = () => groups().map(group => group.children[0].children[0].textContent);
  const summaryOf = group => group.children[0].children.map(child => child.textContent);
  try {
    renderResources();
    assert.equal(groups().length, 0, 'Without a grouping the list stays flat');

    elements.resourceGroupBy.value = 'issue';
    renderResources();
    assert.deepEqual(titles(), ['Issue #25', 'Issue #23', 'No issue number'], 'Groups by issue number, most recent activity first; a name with no number is kept, not dropped');
    assert.deepEqual(summaryOf(groups()[0]), ['Issue #25', '3 resources', 'Succeeded 2', 'Failed 1', '$0.85', 'last 5m ago'], 'A group shows its size, status mix, total cost and last activity');
    assert.deepEqual(summaryOf(groups()[1]), ['Issue #23', '1 resource', 'Succeeded 1', 'last 5m ago'], 'No cost is shown when a group cost nothing');
    assert.deepEqual(groups().map(group => group.open), [false, false, false], 'Groups start collapsed, so every issue is visible at once');
    assert.equal(groups()[0].children[1].querySelectorAll('th button').length, 0, 'The sort controls of the flat table are not repeated in each group');
    assert.equal(groups()[0].children[1].querySelectorAll('tbody')[0].children.length, 3);

    // A group the person opens stays open when the list refreshes.
    groups()[1].open = true;
    groups()[1].handlers.toggle();
    groups()[0].open = false;
    groups()[0].handlers.toggle();
    renderResources();
    assert.deepEqual(groups().map(group => group.open), [false, true, false], 'Open and closed groups survive the 10 second refresh');

    elements.resourceGroupBy.value = 'kind';
    renderResources();
    assert.deepEqual(groups().map(group => group.open), [true], 'A single group has nothing to hide behind, so it starts open');
    elements.resourceGroupBy.value = 'issue';
    renderResources();

    for (const [grouping, expected] of [
      ['task', ['aidlc-review-25', 'aidlc-25', 'aidlc-23', 'hello']],
      ['spawner', ['aidlc-review', 'aidlc', 'No spawner']],
      ['status', ['Failed', 'Succeeded']],
      ['kind', ['TaskRecord']],
    ]) {
      elements.resourceGroupBy.value = grouping;
      renderResources();
      assert.deepEqual(titles(), expected, `Group by ${grouping}`);
    }

    elements.resourceGroupBy.value = 'issue';
    elements.resourceSearch.value = 'no-such-run';
    renderResources();
    assert.equal(groups().length, 0, 'With nothing to show there are no empty groups');
    assert.match(elements.resourceList.children[0].textContent, /^No resources match your filters/);
  } finally {
    delete global.formatSessionRecency;
  }
}

function testRunsEntryOpensRunHistoryGroupedByIssue() {
  const saved = {setConsoleView: global.setConsoleView, openResourceInventory: global.openResourceInventory, elements: global.elements};
  const calls = [];
  global.setConsoleView = view => calls.push(`view:${view}`);
  global.openResourceInventory = kind => calls.push(`inventory:${kind}`);
  global.elements = {resourceGroupBy: {value: ''}};
  try {
    showRuns();
    assert.deepEqual(calls, ['view:resources', 'inventory:taskrecords']);
    assert.equal(elements.resourceGroupBy.value, 'issue', 'Runs opens the history grouped by issue');
  } finally {
    global.setConsoleView = saved.setConsoleView;
    global.openResourceInventory = saved.openResourceInventory;
    if (saved.elements === undefined) delete global.elements;
    else global.elements = saved.elements;
  }
}

function testStatusBarIsHiddenOnSessionsAndShownOnEveryOtherPage() {
  const navigationButton = () => ({setAttribute() {}, removeAttribute() {}});
  global.state = {consoleView: 'overview', selected: {}, sessions: []};
  global.elements = {
    overviewView: {hidden: false}, sessionsView: {hidden: true}, agentsView: {hidden: true}, statusBar: {hidden: false},
    resourcesView: {hidden: true}, resourceDetailPanel: {hidden: true}, adminView: {hidden: true}, sessionSidebar: {hidden: true},
    overviewButton: navigationButton(), sessionsButton: navigationButton(), agentsButton: navigationButton(), runsButton: navigationButton(),
    automationButton: navigationButton(), resourcesButton: navigationButton(), adminButton: navigationButton(), resourceKind: {value: ''},
  };
  global.updateCurrentRequest = () => {};
  global.resizeComposer = () => {};
  global.updateJumpToLatest = () => {};
  global.setSidebarOpen = () => {};
  const savedLoaders = {loadAgentConfigs: global.loadAgentConfigs, loadAdmin: global.loadAdmin};
  global.loadAgentConfigs = () => {};
  global.loadAdmin = () => {};
  try {
    for (const view of ['overview', 'agents', 'resources', 'admin']) {
      setConsoleView(view);
      assert.equal(elements.statusBar.hidden, false, `The status bar is shown on ${view}`);
    }
    setConsoleView('sessions');
    assert.equal(elements.statusBar.hidden, true, 'Sessions has its own composer footer, so the status bar steps aside');
    setConsoleView('overview');
    assert.equal(elements.statusBar.hidden, false);
  } finally {
    Object.assign(global, savedLoaders);
  }
}

function testStatusBarSaysHowFreshTheDataIs() {
  const second = 1000;
  const now = Date.UTC(2026, 11, 2, 12, 0, 0);
  assert.deepEqual(statusBarState(now, 0, false), {state: 'loading', text: 'Connecting…'});
  assert.deepEqual(statusBarState(now, now - 2 * second, false), {state: 'live', text: 'Live · updated just now'});
  assert.deepEqual(statusBarState(now, now - 12 * second, false), {state: 'live', text: 'Live · updated 12s ago'});
  assert.deepEqual(statusBarState(now, now - 29 * second, false).state, 'live', 'Refreshes are 10 seconds apart, so 29 seconds is still current');
  assert.deepEqual(statusBarState(now, now - 30 * second, false), {state: 'stale', text: 'Not updating · last updated 30s ago'});
  assert.deepEqual(statusBarState(now, now - 190 * second, false), {state: 'stale', text: 'Not updating · last updated 3m ago'});
  assert.deepEqual(statusBarState(now, now - 8 * second, true), {state: 'offline', text: 'Connection lost · last updated 8s ago'}, 'A failed refresh wins over a recent success');
  assert.deepEqual(statusBarState(now, 0, true), {state: 'offline', text: 'Connection lost · retrying'});

  global.elements = {statusDot: {dataset: {}}, statusText: {textContent: ''}};
  global.state = {lastRefreshAt: Date.now() - 12 * second, connectionFailed: false};
  try {
    renderStatusBar();
    assert.equal(elements.statusDot.dataset.state, 'live');
    assert.match(elements.statusText.textContent, /^Live · updated 1[2-3]s ago$/);
    state.connectionFailed = true;
    renderStatusBar();
    assert.equal(elements.statusDot.dataset.state, 'offline');
  } finally {
    delete global.elements;
    delete global.state;
  }
}

function testRunsBadgeCountsStartingAndRunningTasks() {
  global.elements = {runsLiveCount: {textContent: '', hidden: true}};
  const task = (name, phase) => ({namespace: 'default', name, phase, createdAt: '2026-12-01T10:00:00Z'});
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task('a', 'Running'), task('b', 'Pending'), task('c', 'Succeeded'), task('d', 'Waiting')]};
  const records = {resource: 'taskrecords', kind: 'TaskRecord', label: 'Task records', items: [task('uid', 'Running')]};
  try {
    renderRunsBadge([records, tasks]);
    assert.deepEqual([elements.runsLiveCount.textContent, elements.runsLiveCount.hidden], ['2', false], 'Only starting and running Tasks count; records, finished and waiting ones do not');
    renderRunsBadge([{...tasks, items: tasks.items.slice(2)}]);
    assert.equal(elements.runsLiveCount.hidden, true, 'Nothing active means no badge');
  } finally {
    delete global.elements;
  }
}

function testSidebarUserCardShowsWhoIsSignedIn() {
  global.elements = {sidebarUserAvatar: {textContent: ''}, sidebarUserName: {textContent: ''}, sidebarUserDetail: {textContent: ''}};
  try {
    renderSidebarUser('oidc:alice');
    assert.deepEqual([elements.sidebarUserName.textContent, elements.sidebarUserDetail.textContent, elements.sidebarUserAvatar.textContent], ['oidc:alice', 'Signed in', 'A'], 'The avatar uses the name without its identity-provider prefix');
    renderSidebarUser(undefined);
    assert.deepEqual([elements.sidebarUserName.textContent, elements.sidebarUserDetail.textContent, elements.sidebarUserAvatar.textContent], ['Signed in', 'Shared console token', 'K'], 'Token mode has no person to name, and says so');
  } finally {
    delete global.elements;
  }
}

async function testRefreshUpdatesTheStatusBar() {
  setupResourceInspector();
  state.resourceGroups = [];
  const inventory = {groups: [{name: 'Workloads', resources: [{resource: 'tasks', kind: 'Task', label: 'Tasks', items: []}]}]};
  const saved = {api: global.api, showToast: global.showToast, renderOverview: global.renderOverview, renderResourceKindOptions: global.renderResourceKindOptions, loadResources: global.loadResources};
  global.loadResources = realLoadResources;
  const toasts = [];
  global.showToast = message => toasts.push(message);
  global.renderOverview = () => {};
  global.renderResourceKindOptions = () => {};
  try {
    global.api = async () => inventory;
    await loadResources({quiet: true});
    assert.equal(elements.statusDot.dataset.state, 'live', 'A successful refresh makes the footer live');
    assert.equal(state.connectionFailed, false);
    assert.ok(state.lastRefreshAt > 0);
    const refreshedAt = state.lastRefreshAt;

    global.api = async () => { throw new Error('connection refused'); };
    await loadResources({quiet: true});
    assert.equal(elements.statusDot.dataset.state, 'offline', 'A failed refresh turns the footer red even when it stays quiet');
    assert.match(elements.statusText.textContent, /^Connection lost · last updated /);
    assert.equal(state.lastRefreshAt, refreshedAt, 'The time of the last good refresh is kept');
    assert.deepEqual(toasts, [], 'The 10 second background refresh does not pop up an error');

    await loadResources();
    assert.deepEqual(toasts, ['connection refused'], 'A refresh the person asked for does report the error');

    global.api = async () => inventory;
    await loadResources({quiet: true});
    assert.equal(elements.statusDot.dataset.state, 'live', 'It recovers by itself on the next good refresh');
  } finally {
    Object.assign(global, saved);
  }
}

function testResourceLocations() {
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources'), {namespace: 'team-a', resource: undefined, name: undefined});
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/tasks/build'), {namespace: 'team-a', resource: 'tasks', name: 'build'});
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/tasks/build/'), {namespace: 'team-a', resource: 'tasks', name: 'build'});
  assert.equal(resourceLocation('/namespaces/team-a/resources/tasks'), null);
  assert.equal(resourceLocation('/namespaces/team-a/resources/tasks/build/extra'), null);
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/sessions/worker'), {namespace: 'team-a', resource: 'sessions', name: 'worker'});
  assert.equal(resourceLocation('/namespaces/team-a/sessions/worker'), null);
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions/worker'), {namespace: 'team-a', name: 'worker'});
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions/worker/'), {namespace: 'team-a', name: 'worker'});
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions'), {namespace: 'team-a', name: undefined});
  assert.equal(sessionLocation('/namespaces/team-a/resources/sessions/worker'), null);
}

function testResourceRelationshipHelpersResolveExistingAndMissingResources() {
  const task = {name: 'fix-console', namespace: 'default', phase: 'Running'};
  const collection = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  global.state = {
    namespace: 'default',
    resourceGroups: [{name: 'Workloads', resources: [collection]}],
  };

  assert.equal(resourceReferenceKey({resource: 'tasks', name: 'fix-console'}), 'tasks/fix-console');
  assert.deepEqual(resourceEntryForReference({resource: 'tasks', kind: 'Task', name: 'fix-console'}), {collection: {...collection, group: 'Workloads'}, item: task});
  assert.deepEqual(resourceEntryForReference({resource: 'workspaces', kind: 'Workspace', name: 'missing'}), {
    collection: {resource: 'workspaces', kind: 'Workspace', label: 'Workspace'},
    item: {name: 'missing', namespace: 'default', phase: 'Missing', missing: true},
  });

  const creates = {
    source: {resource: 'taskspawners', name: 'issues'},
    target: {resource: 'tasks', name: 'fix-console'},
    relationship: 'creates',
  };
  const uses = {
    source: {resource: 'tasks', name: 'fix-console'},
    target: {resource: 'workspaces', name: 'repository'},
    relationship: 'uses',
  };
  assert.deepEqual(resourceRelationshipsForFocus([creates, uses], 'tasks/fix-console'), {
    incoming: [creates],
    outgoing: [uses],
  });
}

function testResourceViewTabsSupportKeyboardNavigation() {
  let focused = false;
  let prevented = false;
  const diagramTab = {
    setAttribute(name, value) { this[name] = value; },
    click() { setResourceView('diagram'); },
    focus() { focused = true; },
  };
  const inventoryTab = {
    setAttribute(name, value) { this[name] = value; },
    click() { setResourceView('inventory'); },
    focus() {},
  };
  global.elements = {
    resourceDiagramTab: diagramTab,
    resourceInventoryTab: inventoryTab,
    resourceDiagramPanel: {hidden: false},
    resourceInventoryPanel: {hidden: true},
  };

  setResourceView('inventory');
  assert.equal(elements.resourceDiagramPanel.hidden, true);
  assert.equal(elements.resourceInventoryPanel.hidden, false);
  assert.equal(inventoryTab['aria-selected'], 'true');

  handleResourceViewTabKeydown({
    target: inventoryTab,
    key: 'ArrowRight',
    preventDefault() { prevented = true; },
  });
  assert.equal(elements.resourceDiagramPanel.hidden, false);
  assert.equal(focused, true);
  assert.equal(prevented, true);
}

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return {promise, resolve, reject};
}

function resourceElement(tagName = 'div') {
  return {
    tagName, children: [], dataset: {}, attributes: {}, handlers: {}, value: '', textContent: '', hidden: false,
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    setAttribute(name, value) { this.attributes[name] = value; },
    removeAttribute(name) { delete this.attributes[name]; },
    addEventListener(name, handler) { this.handlers[name] = handler; },
    focus() { document.activeElement = this; },
    click() { return this.handlers.click?.({button: 0, preventDefault() {}}); },
    contains(element) { return this === element || this.querySelectorAll('*').includes(element); },
    querySelectorAll(selector) {
      const descendants = this.children.flatMap(child => [child, ...child.querySelectorAll('*')]);
      if (selector === '*') return descendants;
      if (selector === 'a[data-resource-key]') return descendants.filter(child => child.tagName === 'a' && child.dataset.resourceKey);
      if (selector === 'th button') return descendants.filter(child => child.tagName === 'th').flatMap(child => child.children);
      return descendants.filter(child => child.tagName === selector);
    },
  };
}

function setupResourceInspector() {
  global.document = {createElement: resourceElement};
  global.formatSessionRecency = () => '5m ago';
  global.state = {
    consoleView: 'resources', namespace: 'default', namespaceGeneration: 0, resourceListGeneration: 0, resourceGroups: [], resourceRelationships: [],
    resourceDetail: null, resourceDetailGeneration: 0, resourceDetailLogGeneration: 0,
  };
  global.elements = Object.fromEntries([
    'overviewView', 'sessionsView', 'agentsView', 'statusBar', 'resourcesView', 'adminView', 'sessionSidebar',
    'overviewButton', 'sessionsButton', 'agentsButton', 'runsButton', 'automationButton', 'resourcesButton', 'adminButton', 'backToResources',
    'resourceKind', 'resourceStatusChips', 'resourceGroupBy', 'statusDot', 'statusText', 'resourceTotalCount', 'resourceTypeList', 'resourceListTitle', 'resourceListCount', 'resourceListSummary',
    'resourceSearch', 'resourceStatus', 'resourceSort', 'resourceList',
    'resourceInventoryPanel', 'resourceDiagramPanel', 'resourceInventoryTab', 'resourceRelationshipFocus',
    'resourceDetailTitle', 'resourceDetailSubtitle', 'resourceDetailTabs', 'resourceDetailSummaryTab',
    'resourceDetailRelationshipsTab', 'resourceDetailLogsTab', 'resourceDetailManifestTab',
    'resourceDetailSummaryPanel', 'resourceDetailRelationshipsPanel', 'resourceDetailLogsPanel',
    'resourceDetailManifestPanel', 'resourceDetailSummary', 'resourceDetailMessage', 'resourceDetailConfig', 'resourceDetailRelationships',
    'refreshResourceLogs', 'resourceDetailLogs', 'resourceDetailYAML', 'resourceDetailPanel',
    'taskSpawnerRunForm', 'taskSpawnerRunValues', 'taskSpawnerRunError', 'taskSpawnerRunButton',
    'taskSpawnerLifecycle', 'taskSpawnerLifecycleButton', 'taskSpawnerLifecycleStatus', 'taskSpawnerLifecycleError',
  ].map(name => [name, resourceElement()]));
  elements.resourceDetailTabs.append(elements.resourceDetailSummaryTab, elements.resourceDetailRelationshipsTab, elements.resourceDetailLogsTab, elements.resourceDetailManifestTab);
  elements.resourceDetailPanel.append(elements.resourceDetailTitle, elements.resourceDetailTabs, elements.resourceDetailRelationships, elements.refreshResourceLogs);
  elements.resourceSort.value = 'created-desc';
  elements.resourceDiagramPanel.hidden = true;
}

function testResourceInventoryFilteringSortingAndColumns() {
  setupResourceInspector();
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
    {namespace: 'default', name: 'zeta', phase: 'Running', createdAt: '2026-11-01T00:00:00Z'},
    {namespace: 'default', name: 'alpha', phase: 'Failed', createdAt: '2026-11-02T00:00:00Z'},
  ]};
  state.resourceGroups = [{name: 'Workloads', resources: [tasks,
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [{namespace: 'default', name: 'repo'}]},
  ]}];
  elements.resourceKind.value = allResourceKind;
  renderResources();
  let table = elements.resourceList.children[0];
  assert.deepEqual(table.querySelectorAll('th').map(cell => cell.textContent || cell.children[0].textContent), ['Name', 'Kind', 'Status', 'Created ↓']);
  assert.equal(table.querySelectorAll('a')[0].textContent, 'alpha');
  elements.resourceStatus.value = 'Running';
  elements.resourceSearch.value = 'zeta';
  renderResources();
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children.length, 1);
  assert.equal(elements.resourceList.querySelectorAll('a')[0].textContent, 'zeta');
  assert.equal(elements.resourceListSummary.textContent, '1 of 3 resources match your filters.');
  elements.resourceSearch.value = 'absent';
  renderResources();
  assert.equal(elements.resourceList.children[0].textContent, 'No resources match your filters. Try another search or status.');
  elements.resourceStatus.value = '';
  elements.resourceSearch.value = '';
  selectResourceKind('tasks');
  assert.equal(elements.resourceList.querySelectorAll('th').length, 3);
  elements.resourceList.querySelectorAll('th button')[0].click();
  assert.equal(elements.resourceSort.value, 'name-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[0].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  elements.resourceList.querySelectorAll('th button')[0].click();
  assert.equal(elements.resourceSort.value, 'name-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[1].click();
  assert.equal(elements.resourceSort.value, 'status-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[1].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  elements.resourceList.querySelectorAll('th button')[1].click();
  assert.equal(elements.resourceSort.value, 'status-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[2].click();
  assert.equal(elements.resourceSort.value, 'created-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[2].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[2].click();
  assert.equal(elements.resourceSort.value, 'created-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  assert.deepEqual(sortResourceEntries(resourceEntries([tasks], 'tasks'), 'created-asc').map(entry => entry.item.name), ['zeta', 'alpha']);
  assert.deepEqual(sortResourceEntries(resourceEntries([tasks], 'tasks'), 'status-desc').map(entry => entry.item.name), ['zeta', 'alpha']);
  elements.resourceStatus.value = 'Failed';
  selectResourceKind('workspaces');
  assert.equal(elements.resourceStatus.value, '');
}

async function testResourceDetailsIgnoreStaleResponses() {
  setupResourceInspector();
  const manifestRequests = [];
  global.api = requestPath => {
    const request = deferred();
    manifestRequests.push({path: requestPath, ...request});
    return request.promise;
  };
  const logRequests = [];
  global.apiText = requestPath => {
    const request = deferred();
    logRequests.push({path: requestPath, ...request});
    return request.promise;
  };

  const first = openResourceDetail(
    {resource: 'tasks', kind: 'Task'},
    {namespace: 'default', name: 'first'},
  );
  const second = openResourceDetail(
    {resource: 'tasks', kind: 'Task'},
    {namespace: 'default', name: 'second'},
  );

  assert.equal(elements.resourceDetailTitle.textContent, 'Task second');
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, false);
  assert.equal(logRequests[1].path, '/api/resources/tasks/default/second/logs');
  manifestRequests[1].resolve({yaml: 'name: second'});
  logRequests[1].resolve('second logs');
  await second;
  assert.equal(elements.resourceDetailYAML.textContent, 'name: second');
  assert.equal(elements.resourceDetailLogs.textContent, 'second logs');
  assert.equal(elements.refreshResourceLogs.disabled, false);

  manifestRequests[0].resolve({yaml: 'name: first'});
  logRequests[0].resolve('first logs');
  await first;
  assert.equal(elements.resourceDetailYAML.textContent, 'name: second');
  assert.equal(elements.resourceDetailLogs.textContent, 'second logs');
}

async function testTaskSpawnerRun() {
  setupResourceInspector();
  let postRequests = 0;
  let refreshed = 0;
  let toast = '';
  let creation = deferred();
  global.loadResources = async () => { refreshed++; };
  global.showToast = message => { toast = message; };
  global.apiText = async () => 'No logs yet.';
  global.api = (requestPath, options) => {
    if (!options) return Promise.resolve({yaml: 'kind: TaskSpawner'});
    postRequests++;
    assert.equal(requestPath, '/api/resources/taskspawners/team-a/daily/run');
    assert.equal(options.method, 'POST');
    assert.deepEqual(JSON.parse(options.body), {values: 'Title: Fix login'});
    return creation.promise;
  };

  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  assert.equal(elements.taskSpawnerRunForm.hidden, false);
  assert.equal(elements.taskSpawnerRunButton.disabled, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, true);
  elements.taskSpawnerRunValues.value = 'Title: Fix login';

  let prevented = false;
  const event = {preventDefault() { prevented = true; }};
  const failedRun = runTaskSpawner(event);
  await runTaskSpawner(event);
  assert.equal(prevented, true);
  assert.equal(postRequests, 1);
  assert.equal(elements.taskSpawnerRunButton.disabled, true);
  assert.equal(elements.taskSpawnerRunButton.textContent, 'Creating task…');
  creation.reject(new Error('Task creation denied'));
  await failedRun;
  assert.equal(elements.taskSpawnerRunButton.disabled, false);
  assert.equal(elements.taskSpawnerRunError.textContent, 'Task creation denied');
  assert.equal(elements.taskSpawnerRunValues.value, 'Title: Fix login');

  creation = deferred();
  const successfulRun = runTaskSpawner(event);
  assert.equal(elements.taskSpawnerRunError.textContent, '');
  creation.resolve({namespace: 'team-a', name: 'daily-manual-abcde'});
  await successfulRun;
  assert.equal(postRequests, 2);
  assert.equal(refreshed, 1);
  assert.equal(toast, 'Created Task daily-manual-abcde');
  assert.equal(elements.resourceDetailTitle.textContent, 'Task daily-manual-abcde');
  assert.equal(elements.taskSpawnerRunForm.hidden, true);
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, false);
}

async function testTaskSpawnerRunIgnoresStaleResponses() {
  const creation = deferred();
  global.api = (_path, options) => options ? creation.promise : Promise.resolve({yaml: 'kind: Workspace'});
  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  const run = runTaskSpawner({preventDefault() {}});
  await openResourceDetail({resource: 'workspaces', kind: 'Workspace'}, {namespace: 'team-a', name: 'repository'});
  creation.resolve({namespace: 'team-a', name: 'daily-manual-abcde'});
  await run;
  assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
  assert.equal(elements.taskSpawnerRunForm.hidden, true);
  assert.equal(elements.taskSpawnerRunError.textContent, '');
}

async function testTaskSpawnerSuspension() {
  setupResourceInspector();
  let mutation = deferred();
  let postRequests = 0;
  let refreshed = 0;
  const toasts = [];
  global.loadResources = async () => { refreshed++; };
  global.showToast = message => { toasts.push(message); };
  global.api = (requestPath, options) => {
    if (!options) return Promise.resolve({yaml: 'suspend: false', suspended: false});
    postRequests++;
    assert.equal(options.method, 'POST');
    assert.equal(requestPath, `/api/resources/taskspawners/team-a/daily/${postRequests === 3 ? 'resume' : 'suspend'}`);
    return mutation.promise;
  };
  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily', phase: 'Suspended'});
  assert.equal(elements.taskSpawnerLifecycle.hidden, false);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, false);
  elements.taskSpawnerRunValues.value = 'Title: Operator request';

  const failed = toggleTaskSpawnerSuspension();
  await toggleTaskSpawnerSuspension();
  assert.equal(postRequests, 1);
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspending…');
  mutation.reject(new Error('Permission denied'));
  await failed;
  assert.equal(elements.taskSpawnerLifecycleError.textContent, 'Permission denied');
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, false);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');

  mutation = deferred();
  const suspended = toggleTaskSpawnerSuspension();
  assert.equal(elements.taskSpawnerLifecycleError.textContent, '');
  mutation.resolve({yaml: 'suspend: true', suspended: true});
  await suspended;
  assert.equal(elements.resourceDetailYAML.textContent, 'suspend: true');
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resume');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Automatic task creation is suspended.');
  assert.equal(elements.taskSpawnerRunValues.value, 'Title: Operator request');
  assert.equal(elements.taskSpawnerRunButton.disabled, false);

  mutation = deferred();
  const resumed = toggleTaskSpawnerSuspension();
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resuming…');
  mutation.resolve({yaml: 'suspend: false', suspended: false});
  await resumed;
  assert.equal(elements.resourceDetailYAML.textContent, 'suspend: false');
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Automatic task creation is enabled.');
  assert.equal(refreshed, 2);
  assert.deepEqual(toasts, ['TaskSpawner daily suspend requested', 'TaskSpawner daily resume requested']);
}

async function testTaskSpawnerSuspensionIgnoresStaleResponses() {
  for (const fail of [false, true]) {
    const mutation = deferred();
    global.api = (requestPath, options) => options ? mutation.promise : Promise.resolve(requestPath.includes('/workspaces/')
      ? {yaml: 'kind: Workspace'} : {yaml: 'suspend: true', suspended: true});
    await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily', phase: 'Running'});
    assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resume');
    const pending = toggleTaskSpawnerSuspension();
    await openResourceDetail({resource: 'workspaces', kind: 'Workspace'}, {namespace: 'team-a', name: 'repository'});
    if (fail) mutation.reject(new Error('Request failed'));
    else mutation.resolve({yaml: 'suspend: false', suspended: false});
    await pending;
    assert.equal(elements.taskSpawnerLifecycle.hidden, true);
    assert.equal(elements.taskSpawnerLifecycleError.textContent, '');
    assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
    assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
    assert.equal(elements.resourceDetailYAML.textContent, 'kind: Workspace');
  }
}

async function testTaskSpawnerSuspensionWaitsForManifest() {
  const manifest = deferred();
  let requests = 0;
  global.api = () => { requests++; return manifest.promise; };
  const opening = openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  await toggleTaskSpawnerSuspension();
  assert.equal(requests, 1);
  manifest.reject(new Error('Cannot read TaskSpawner'));
  await opening;
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  assert.equal(elements.resourceDetailYAML.textContent, 'Cannot read TaskSpawner');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Suspension state unavailable.');
}

async function testRefreshReportsOptionFailures() {
  let message = '';
  global.loadSessions = async () => {};
  global.loadOptions = async () => { throw new Error('options unavailable'); };
  global.loadResources = async () => {};
  global.showToast = value => { message = value; };

  await refreshConsole();

  assert.equal(message, 'options unavailable');
}

function testResourceDetailTabsSupportKeyboardNavigation() {
  let clicked = false;
  let focused = false;
  let prevented = false;
  const logsTab = {hidden: false};
  const manifestTab = {
    click() { clicked = true; },
    focus() { focused = true; },
  };
  global.elements = {
    resourceDetailSummaryTab: {hidden: false},
    resourceDetailRelationshipsTab: {hidden: false},
    resourceDetailLogsTab: logsTab,
    resourceDetailManifestTab: manifestTab,
  };

  handleResourceDetailTabKeydown({
    target: logsTab,
    key: 'ArrowRight',
    preventDefault() { prevented = true; },
  });

  assert.equal(clicked, true);
  assert.equal(focused, true);
  assert.equal(prevented, true);
  clicked = false;
  logsTab.hidden = true;
  handleResourceDetailTabKeydown({target: elements.resourceDetailRelationshipsTab, key: 'ArrowRight', preventDefault() {}});
  assert.equal(clicked, true);
}

async function testResourceInspectorSummaryRelationshipsAndClose() {
  setupResourceInspector();
  const task = {namespace: 'default', name: 'fix-login', phase: 'Failed', message: 'Command exited with status 1'};
  const workspace = {namespace: 'default', name: 'repository'};
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  state.resourceGroups = [{name: 'Resources', resources: [tasks,
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [workspace]},
  ]}];
  state.resourceRelationships = [{source: {resource: 'tasks', name: task.name}, target: {resource: 'workspaces', name: workspace.name}, relationship: 'uses'}];
  const pending = deferred();
  global.api = request => request.includes('/tasks/') ? pending.promise : Promise.resolve({yaml: 'kind: Workspace'});
  global.apiText = async () => 'Task logs';
  const opening = openResourceDetail(tasks, task);
  assert.equal(elements.resourceDetailPanel.hidden, false);
  assert.equal(elements.resourceDetailMessage.textContent, task.message);
  assert.deepEqual(elements.resourceDetailSummary.children.map(child => child.textContent), [
    'Kind', 'Task', 'Namespace', 'default', 'Name', 'fix-login', 'Status', 'Failed', 'Created', '—',
  ]);
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].dataset.selected, 'true');
  setResourceDetailView('relationships');
  assert.equal(elements.resourceDetailRelationshipsPanel.hidden, false);
  const related = elements.resourceDetailRelationships.querySelectorAll('button')[0];
  assert.equal(related.textContent, 'Workspace/repository · uses');
  await related.click();
  assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
  assert.equal(elements.resourceDetailLogsTab.hidden, true);
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  closeResourceDetail();
  assert.equal(elements.resourceDetailPanel.hidden, true);
  assert.equal(state.resourceDetail, null);
  assert.equal(state.resourceDetailTask, null);
  assert.equal(document.activeElement.dataset.resourceKey, 'workspaces/repository');
  pending.resolve({yaml: 'stale manifest'});
  await opening;
  assert.equal(elements.resourceDetailYAML.textContent, 'kind: Workspace');
}

async function testResourceInspectorRefresh() {
  setupResourceInspector();
  const task = {namespace: 'default', name: 'fix-login', phase: 'Running'};
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  const workspace = {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [{namespace: 'default', name: 'repository'}]};
  let inventory = {groups: [{name: 'Workloads', resources: [tasks, workspace]}]};
  const relationships = [{source: {resource: 'tasks', name: task.name}, target: {resource: 'workspaces', name: 'repository'}, relationship: 'uses'}];
  state.resourceRelationships = relationships;
  state.resourceGroups = inventory.groups;
  const manifest = deferred();
  const logs = deferred();
  global.api = request => request.startsWith('/api/resources?') ? Promise.resolve(inventory) : manifest.promise;
  global.apiText = () => logs.promise;
  const renderKinds = global.renderResourceKindOptions;
  const renderSummary = global.renderOverview;
  const toast = global.showToast;
  const messages = [];
  global.showToast = message => messages.push(message);
  global.renderResourceKindOptions = () => {};
  global.renderOverview = () => {};
  try {
    const opening = openResourceDetail(tasks, task);
    setResourceDetailView('relationships');
    const relatedButton = elements.resourceDetailRelationships.querySelectorAll('button')[0];
    relatedButton.focus();
    elements.resourceStatus.value = 'Running';
    inventory = {groups: [{name: 'Workloads', resources: [{...tasks, items: [{...task, phase: 'Failed', message: 'Command failed'}]}, workspace]}], relationships};
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, false);
    assert.equal(state.resourceDetail.item.phase, 'Failed');
    assert.equal(elements.resourceDetailMessage.textContent, 'Command failed');
    assert.equal(elements.resourceStatus.value, 'Running');
    assert.equal(elements.resourceList.children[0].textContent, 'No resources match your filters. Try another search or status.');
    assert.notEqual(document.activeElement, relatedButton);
    assert.equal(document.activeElement.dataset.relationshipKey, relatedButton.dataset.relationshipKey);
    assert.equal(elements.resourceDetailRelationships.contains(document.activeElement), true);
    const detailGeneration = state.resourceDetailGeneration;
    const logGeneration = state.resourceDetailLogGeneration;
    inventory = {groups: [{name: 'Workloads', resources: [{...tasks, items: []}]}]};
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, true);
    assert.equal(state.resourceDetail, null);
    assert.equal(state.resourceDetailTask, null);
    assert.equal(state.resourceDetailSpawner, null);
    assert.equal(state.resourceDetailGeneration, detailGeneration + 1);
    assert.equal(state.resourceDetailLogGeneration, logGeneration + 1);
    assert.equal(document.activeElement, elements.resourceInventoryTab);
    assert.deepEqual(messages, ['Task fix-login no longer exists']);
    manifest.resolve({yaml: 'stale manifest'});
    logs.resolve('stale logs');
    await opening;
    assert.equal(elements.resourceDetailYAML.textContent, 'Loading manifest…');
    assert.equal(elements.resourceDetailLogs.textContent, 'Loading logs…');
    state.resourceGroups = [{name: 'Workloads', resources: [tasks, workspace]}];
    await openResourceDetail(tasks, task);
    elements.resourceSearch.focus();
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, true);
    assert.equal(document.activeElement, elements.resourceSearch);
  } finally {
    global.renderResourceKindOptions = renderKinds;
    global.renderOverview = renderSummary;
    global.showToast = toast;
  }
}

testViewsWithoutNamespace();
testReturningToSessionsRefreshesCurrentRequest();
testResourceInventorySupportsAllTypesAndSearch();
testResourceTableLinks();
testResourceTableShowsFriendlyTitleAndDetail();
testConsoleNavShortcutsHighlightTheirKind();
testRunningNowListsOnlyActiveTasks();
testAgentConfigViewShowsStructuredSectionsAndHints();
testAgentConfigViewShowsActionsOnlyToEditors();
testResourcesEntryClearsTheRunsAndAutomationShortcuts();
testAgentsLocationRecognizesOnlyTheAgentsPage();
testAgentsPageShowsEveryConfigWithItsSkillsAndSubagents();
testStatusChipsFilterAndFollowTheSearch();
testResourcesCanBeGroupedWithTotals();
testRunsEntryOpensRunHistoryGroupedByIssue();
testStatusBarIsHiddenOnSessionsAndShownOnEveryOtherPage();
testStatusBarSaysHowFreshTheDataIs();
testRunsBadgeCountsStartingAndRunningTasks();
testSidebarUserCardShowsWhoIsSignedIn();
testResourceLocations();
testResourceInventoryFilteringSortingAndColumns();
testResourceRelationshipHelpersResolveExistingAndMissingResources();
testResourceViewTabsSupportKeyboardNavigation();
testResourceDetailsIgnoreStaleResponses()
  .then(() => testResourceInspectorRefresh())
  .then(() => testTaskSpawnerRun())
  .then(() => testTaskSpawnerRunIgnoresStaleResponses())
  .then(() => testTaskSpawnerSuspension())
  .then(() => testTaskSpawnerSuspensionIgnoresStaleResponses())
  .then(() => testTaskSpawnerSuspensionWaitsForManifest())
  .then(() => testRefreshReportsOptionFailures())
  .then(() => testResourceInspectorSummaryRelationshipsAndClose())
  .then(() => testResourceDetailTabsSupportKeyboardNavigation())
  .then(() => testRefreshUpdatesTheStatusBar())
  .then(() => testAgentConfigEditorSendsExactRequests())
  .then(() => testLoadAgentConfigsFetchesEachConfigAndHandlesFailure())
  .then(() => testEditorWorksOnAnyConfigAndRefreshesTheAgentsPage())
  .then(() => testAgentConfigEditorKeepsTheDialogOpenOnErrorAndRemovesOnConfirm())
  .then(() => process.stdout.write('Console resources tests passed\n'));
