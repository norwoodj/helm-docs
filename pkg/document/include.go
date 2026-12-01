/*
Copyright The Helm Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

Modifications: adapted from pkg/engine/engine.go of Helm v3. The map of included
names is private to the function and the recursion error is returned without
the context added by every nested call.
*/

package document

import (
	"errors"
	"fmt"
	"strings"
	"text/template"
)

const recursionMaxNums = 1000

type includeRecursionError struct {
	name string
}

func (e *includeRecursionError) Error() string {
	return fmt.Sprintf("unable to execute template: rendering template has a nested reference name: %s", e.name)
}

// includeFun returns a function that renders a named template of t to a string,
// so the output can be assigned to a variable or passed to other functions.
func includeFun(t *template.Template) func(string, interface{}) (string, error) {
	includedNames := make(map[string]int)
	return func(name string, data interface{}) (string, error) {
		var buf strings.Builder
		if v, ok := includedNames[name]; ok {
			if v > recursionMaxNums {
				return "", &includeRecursionError{name: name}
			}
			includedNames[name]++
		} else {
			includedNames[name] = 1
		}
		err := t.ExecuteTemplate(&buf, name, data)
		includedNames[name]--
		var recursionErr *includeRecursionError
		if errors.As(err, &recursionErr) {
			return "", recursionErr
		}
		return buf.String(), err
	}
}
