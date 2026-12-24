package edgev2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxSecretValueBytes = 32768

var secretNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

func validSecretName(name string) bool {
	return secretNameRE.MatchString(name) && !reservedSecretPrefix(name)
}

func reservedSecretPrefix(name string) bool {
	return strings.HasPrefix(name, "TAKOFORM_") || strings.HasPrefix(name, "CLOUDFLARE_")
}

// SupportsPrivateInputs reports whether the exact Edge Form 2.0.0 accepts privateInputs.
func SupportsPrivateInputs(formURL string) bool {
	return formURL == WorkerURL || formURL == ContainerURL
}

// RequiredPrivateInputKeys returns the sorted unique secret keys declared by spec.
// For Worker: requiredSecrets. For Container: requiredSecrets union {registryAuthSecret}.
func RequiredPrivateInputKeys(formURL string, spec map[string]any) ([]string, error) {
	if !SupportsPrivateInputs(formURL) {
		return nil, nil
	}
	names, err := optionalArray(spec, 64, "requiredSecrets")
	if err != nil {
		return nil, err
	}
	sorted, err := sortedNames(names, "requiredSecrets", validSecretName)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(sorted)+1)
	seen := make(map[string]bool, len(sorted)+1)
	for _, raw := range sorted {
		name := raw.(string)
		out = append(out, name)
		seen[name] = true
	}
	if formURL == ContainerURL {
		if rawReg, present := spec["registryAuthSecret"]; present {
			regName, ok := rawReg.(string)
			if !ok || !validSecretName(regName) {
				return nil, errors.New("registryAuthSecret must be an uppercase ASCII secret name without reserved prefixes")
			}
			if seen[regName] {
				return nil, errors.New("registryAuthSecret must not collide with requiredSecrets")
			}
			out = append(out, regName)
			slices.Sort(out)
		}
	}
	return out, nil
}

// ValidatePrivateInputs validates a complete supplied privateInputs map (full replacement
// semantics per takoform/spec/v1/http.md Section 8) against the spec's declared secret keys.
func ValidatePrivateInputs(formURL string, spec map[string]any, inputs map[string]string) error {
	if _, ok := KindForURL(formURL); !ok {
		return fmt.Errorf("unsupported exact Form URL %q", formURL)
	}
	if !SupportsPrivateInputs(formURL) {
		if len(inputs) != 0 {
			return errors.New("this Form does not accept private inputs")
		}
		return nil
	}
	requiredKeys, err := RequiredPrivateInputKeys(formURL, spec)
	if err != nil {
		return err
	}
	const mismatch = "private input keys must exactly match declared secret names"
	if len(requiredKeys) != len(inputs) {
		return errors.New(mismatch)
	}
	var regAuthKey string
	if formURL == ContainerURL {
		if rawReg, present := spec["registryAuthSecret"]; present {
			regName, _ := rawReg.(string)
			regAuthKey = regName
		}
	}

	for _, name := range requiredKeys {
		value, ok := inputs[name]
		if !ok {
			return errors.New(mismatch)
		}
		if !utf8.ValidString(value) {
			return fmt.Errorf("private input %q must be valid UTF-8", name)
		}
		if len(value) > maxSecretValueBytes {
			return fmt.Errorf("private input %q exceeds %d UTF-8 bytes", name, maxSecretValueBytes)
		}
		if strings.ContainsRune(value, 0) {
			return fmt.Errorf("private input %q cannot contain NUL", name)
		}
		if name == regAuthKey {
			if err := validateRegistryAuthSecretJSON(name, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateRegistryAuthSecretJSON checks that a Container registryAuthSecret value
// is strict JSON matching {"username":"...","password":"..."} or {"bearer":"..."}
// with no duplicate or unknown keys. Error messages never echo secret values.
func validateRegistryAuthSecretJSON(name, raw string) error {
	invalid := fmt.Errorf("private input %q must be strict JSON formatted as {\"username\":\"...\",\"password\":\"...\"} or {\"bearer\":\"...\"}", name)

	dec := json.NewDecoder(strings.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return invalid
	}
	seen := make(map[string]bool, 2)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return invalid
		}
		key, ok := keyTok.(string)
		if !ok || seen[key] {
			return invalid
		}
		seen[key] = true
		valTok, err := dec.Token()
		if err != nil {
			return invalid
		}
		if _, ok := valTok.(string); !ok {
			return invalid
		}
	}
	endTok, err := dec.Token()
	if err != nil || endTok != json.Delim('}') {
		return invalid
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalid
	}

	if len(seen) == 1 && seen["bearer"] {
		return nil
	}
	if len(seen) == 2 && seen["username"] && seen["password"] {
		return nil
	}
	return invalid
}
