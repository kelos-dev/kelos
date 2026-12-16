// Package watchscope defines the namespace selection shared by the controller and Console.
package watchscope

import (
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/validation"
)

// Namespaces is a comma-separated flag. Omitting it allows all namespaces.
type Namespaces []string

func (n Namespaces) String() string { return strings.Join(n, ",") }

func (n *Namespaces) Set(value string) error {
	names := strings.Split(value, ",")
	for i, name := range names {
		if problems := validation.ValidateNamespaceName(name, false); len(problems) != 0 {
			return fmt.Errorf("invalid namespace %q: %s", name, strings.Join(problems, ", "))
		}
		if slices.Contains(names[:i], name) {
			return fmt.Errorf("duplicate namespace %q", name)
		}
	}
	*n = names
	return nil
}

func (n Namespaces) Allows(name string) bool {
	return len(n) == 0 || slices.Contains(n, name)
}
