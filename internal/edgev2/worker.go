package edgev2

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	workerDefaultHTMLHandling     = "auto-trailing-slash"
	workerDefaultNotFoundHandling = "none"
	workerMaxVars                 = 128
	workerMaxVarValueBytes        = 5120
	workerMaxBindingsPerCategory  = 64
	workerMaxCompatFlags          = 32
)

var (
	compatDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	compatFlagRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]{0,63}$`)
	jsIdentRE    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

	workerBindingCategories = [...]struct {
		field         string
		allowedForms  []string
		mutatesTarget bool
	}{
		{"sqlite", []string{SQLiteDatabaseURL}, true},
		{"kv", []string{KVNamespaceURL}, true},
		{"buckets", []string{ObjectBucketURL}, true},
		{"queues", []string{QueueURL}, true},
		{"actors", []string{ActorNamespaceURL}, true},
		{"actorClients", []string{ActorNamespaceURL}, true},
		{"services", []string{WorkerURL, ContainerURL}, false},
	}
)

func validCompatibilityDate(date string) bool {
	if !compatDateRE.MatchString(date) {
		return false
	}
	_, err := time.Parse("2006-01-02", date)
	return err == nil
}

func validHTMLHandling(value string) bool {
	switch value {
	case "auto-trailing-slash", "drop-trailing-slash", "force-trailing-slash", "none":
		return true
	default:
		return false
	}
}

func validNotFoundHandling(value string) bool {
	switch value {
	case "none", "single-page-application", "404-page":
		return true
	default:
		return false
	}
}

func normalizeManifestRef(value any, field string) (map[string]any, error) {
	manifest, err := closedObject(value, field, "url", "sha256")
	if err != nil {
		return nil, err
	}
	rawURL, err := stringValue(manifest["url"], 1, 8192, field+".url")
	if err != nil {
		return nil, err
	}
	if !validArtifactURL(rawURL) {
		return nil, fmt.Errorf("%s.url must be public HTTPS without credentials, query, or fragment", field)
	}
	digest, ok := manifest["sha256"].(string)
	if !ok || !digestRE.MatchString(digest) {
		return nil, fmt.Errorf("%s.sha256 must be 64 lowercase hexadecimal characters", field)
	}
	return map[string]any{"url": rawURL, "sha256": digest}, nil
}

func validatePartialManifestRef(value any, field string) error {
	if isUnknown(value) {
		return nil
	}
	manifest, err := closedObject(value, field, "url", "sha256")
	if err != nil {
		return err
	}
	if !isUnknown(manifest["url"]) {
		rawURL, err := stringValue(manifest["url"], 1, 8192, field+".url")
		if err != nil {
			return err
		}
		if !validArtifactURL(rawURL) {
			return fmt.Errorf("%s.url must be public HTTPS without credentials, query, or fragment", field)
		}
	}
	if !isUnknown(manifest["sha256"]) {
		digest, ok := manifest["sha256"].(string)
		if !ok || !digestRE.MatchString(digest) {
			return fmt.Errorf("%s.sha256 must be 64 lowercase hexadecimal characters", field)
		}
	}
	return nil
}

func normalizeWorkerSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "compatibilityDate", "compatibilityFlags", "code", "assets", "vars", "requiredSecrets", "bindings"); err != nil {
		return nil, err
	}

	compatDate, ok := spec["compatibilityDate"].(string)
	if !ok || !validCompatibilityDate(compatDate) {
		return nil, errors.New("compatibilityDate must be a valid YYYY-MM-DD UTC date")
	}

	compatFlagsRaw, err := optionalArray(spec, workerMaxCompatFlags, "compatibilityFlags")
	if err != nil {
		return nil, err
	}
	compatFlags := make([]any, 0, len(compatFlagsRaw))
	seenFlags := make(map[string]bool, len(compatFlagsRaw))
	for i, raw := range compatFlagsRaw {
		flag, ok := raw.(string)
		if !ok || !compatFlagRE.MatchString(flag) {
			return nil, fmt.Errorf("compatibilityFlags[%d] must be a valid compatibility flag", i)
		}
		if seenFlags[flag] {
			return nil, fmt.Errorf("duplicate compatibility flag %q", flag)
		}
		seenFlags[flag] = true
		compatFlags = append(compatFlags, flag)
	}

	result := map[string]any{
		"compatibilityDate":  compatDate,
		"compatibilityFlags": compatFlags,
	}

	hasCode := false
	if rawCode, present := spec["code"]; present && rawCode != nil {
		codeObj, err := closedObject(rawCode, "code", "manifest")
		if err != nil {
			return nil, err
		}
		manifest, err := normalizeManifestRef(codeObj["manifest"], "code.manifest")
		if err != nil {
			return nil, err
		}
		result["code"] = map[string]any{"manifest": manifest}
		hasCode = true
	}

	envNames := make(map[string]bool)
	claimName := func(name, source string) error {
		if !jsIdentRE.MatchString(name) {
			return fmt.Errorf("%s name %q must be a valid binding identifier", source, name)
		}
		if envNames[name] {
			return fmt.Errorf("duplicate Worker env binding name %q", name)
		}
		envNames[name] = true
		return nil
	}

	hasAssets := false
	if rawAssets, present := spec["assets"]; present && rawAssets != nil {
		assetsObj, err := closedObject(rawAssets, "assets", "manifest", "binding", "runWorkerFirst", "htmlHandling", "notFoundHandling")
		if err != nil {
			return nil, err
		}
		manifest, err := normalizeManifestRef(assetsObj["manifest"], "assets.manifest")
		if err != nil {
			return nil, err
		}
		runWorkerFirst := false
		if rawRWF, ok := assetsObj["runWorkerFirst"]; ok && rawRWF != nil {
			b, ok := rawRWF.(bool)
			if !ok {
				return nil, errors.New("assets.runWorkerFirst must be a boolean")
			}
			runWorkerFirst = b
		}
		if runWorkerFirst && !hasCode {
			return nil, errors.New("assets.runWorkerFirst requires code to be set")
		}
		htmlHandling := workerDefaultHTMLHandling
		if rawHH, ok := assetsObj["htmlHandling"]; ok && rawHH != nil {
			s, ok := rawHH.(string)
			if !ok || !validHTMLHandling(s) {
				return nil, errors.New("assets.htmlHandling must be auto-trailing-slash, drop-trailing-slash, force-trailing-slash, or none")
			}
			htmlHandling = s
		}
		notFoundHandling := workerDefaultNotFoundHandling
		if rawNFH, ok := assetsObj["notFoundHandling"]; ok && rawNFH != nil {
			s, ok := rawNFH.(string)
			if !ok || !validNotFoundHandling(s) {
				return nil, errors.New("assets.notFoundHandling must be none, single-page-application, or 404-page")
			}
			notFoundHandling = s
		}

		normAssets := map[string]any{
			"manifest":         manifest,
			"runWorkerFirst":   runWorkerFirst,
			"htmlHandling":     htmlHandling,
			"notFoundHandling": notFoundHandling,
		}
		if rawBinding, ok := assetsObj["binding"]; ok && rawBinding != nil {
			if !hasCode {
				return nil, errors.New("assets.binding requires code to be set")
			}
			binding, ok := rawBinding.(string)
			if !ok {
				return nil, errors.New("assets.binding must be a string")
			}
			if err := claimName(binding, "assets.binding"); err != nil {
				return nil, err
			}
			normAssets["binding"] = binding
		}
		result["assets"] = normAssets
		hasAssets = true
	}

	if !hasCode && !hasAssets {
		return nil, errors.New("Worker requires at least one of code or assets")
	}

	vars := map[string]any{}
	if rawVars, present := spec["vars"]; present && rawVars != nil {
		parsed := objectValue(rawVars)
		if parsed == nil || len(parsed) > workerMaxVars {
			return nil, fmt.Errorf("vars must be a string map of at most %d entries", workerMaxVars)
		}
		for name, rawVal := range parsed {
			if err := claimName(name, "vars"); err != nil {
				return nil, err
			}
			val, ok := rawVal.(string)
			if !ok || !utf8.ValidString(val) || len(val) > workerMaxVarValueBytes || strings.ContainsRune(val, 0) {
				return nil, fmt.Errorf("vars.%s must be a valid UTF-8 string of at most %d bytes without NUL", name, workerMaxVarValueBytes)
			}
			vars[name] = val
		}
	}
	result["vars"] = vars

	reqSecretsRaw, err := optionalArray(spec, 64, "requiredSecrets")
	if err != nil {
		return nil, err
	}
	reqSecrets, err := sortedNames(reqSecretsRaw, "requiredSecrets", validSecretName)
	if err != nil {
		return nil, err
	}
	for _, rawName := range reqSecrets {
		if err := claimName(rawName.(string), "requiredSecrets"); err != nil {
			return nil, err
		}
	}
	result["requiredSecrets"] = reqSecrets

	if rawBindings, present := spec["bindings"]; present && rawBindings != nil {
		fields := make([]string, 0, len(workerBindingCategories))
		for _, cat := range workerBindingCategories {
			fields = append(fields, cat.field)
		}
		bindingsObj, err := closedObject(rawBindings, "bindings", fields...)
		if err != nil {
			return nil, err
		}
		normBindings := map[string]any{}
		for _, cat := range workerBindingCategories {
			rawCat, ok := bindingsObj[cat.field]
			if !ok || rawCat == nil {
				continue
			}
			catMap := objectValue(rawCat)
			if catMap == nil || len(catMap) > workerMaxBindingsPerCategory {
				return nil, fmt.Errorf("bindings.%s must be an object of at most %d entries", cat.field, workerMaxBindingsPerCategory)
			}
			if !hasCode && len(catMap) > 0 {
				return nil, fmt.Errorf("bindings.%s requires code to be set", cat.field)
			}
			normCat := make(map[string]any, len(catMap))
			for bindName, refRaw := range catMap {
				if err := claimName(bindName, "bindings."+cat.field); err != nil {
					return nil, err
				}
				ref, err := resourceRef(refRaw, fmt.Sprintf("bindings.%s.%s", cat.field, bindName))
				if err != nil {
					return nil, err
				}
				normCat[bindName] = ref
			}
			normBindings[cat.field] = normCat
		}
		result["bindings"] = normBindings
	}

	return result, nil
}

func validatePartialWorkerSpec(spec map[string]any) error {
	if err := only(spec, "compatibilityDate", "compatibilityFlags", "code", "assets", "vars", "requiredSecrets", "bindings"); err != nil {
		return err
	}
	if !isUnknown(spec["compatibilityDate"]) {
		compatDate, ok := spec["compatibilityDate"].(string)
		if !ok || !validCompatibilityDate(compatDate) {
			return errors.New("compatibilityDate must be a valid YYYY-MM-DD UTC date")
		}
	}
	if rawFlags, present := spec["compatibilityFlags"]; present && !isUnknown(rawFlags) {
		items, err := array(rawFlags, 0, workerMaxCompatFlags, "compatibilityFlags")
		if err != nil {
			return err
		}
		seen := make(map[string]bool, len(items))
		for i, raw := range items {
			if isUnknown(raw) {
				continue
			}
			flag, ok := raw.(string)
			if !ok || !compatFlagRE.MatchString(flag) {
				return fmt.Errorf("compatibilityFlags[%d] must be a valid compatibility flag", i)
			}
			if seen[flag] {
				return fmt.Errorf("duplicate compatibility flag %q", flag)
			}
			seen[flag] = true
		}
	}

	codeRaw, codePresent := spec["code"]
	codeUnknown := codePresent && isUnknown(codeRaw)
	hasKnownCode := codePresent && codeRaw != nil && !codeUnknown
	if hasKnownCode {
		codeObj, err := closedObject(codeRaw, "code", "manifest")
		if err != nil {
			return err
		}
		if err := validatePartialManifestRef(codeObj["manifest"], "code.manifest"); err != nil {
			return err
		}
	}

	envNames := make(map[string]bool)
	claimName := func(name, source string) error {
		if !jsIdentRE.MatchString(name) {
			return fmt.Errorf("%s name %q must be a valid binding identifier", source, name)
		}
		if envNames[name] {
			return fmt.Errorf("duplicate Worker env binding name %q", name)
		}
		envNames[name] = true
		return nil
	}

	assetsRaw, assetsPresent := spec["assets"]
	assetsUnknown := assetsPresent && isUnknown(assetsRaw)
	hasKnownAssets := assetsPresent && assetsRaw != nil && !assetsUnknown
	if hasKnownAssets {
		assetsObj, err := closedObject(assetsRaw, "assets", "manifest", "binding", "runWorkerFirst", "htmlHandling", "notFoundHandling")
		if err != nil {
			return err
		}
		if err := validatePartialManifestRef(assetsObj["manifest"], "assets.manifest"); err != nil {
			return err
		}
		if rawRWF, ok := assetsObj["runWorkerFirst"]; ok && !isUnknown(rawRWF) {
			b, ok := rawRWF.(bool)
			if !ok {
				return errors.New("assets.runWorkerFirst must be a boolean")
			}
			if b && !codePresent {
				return errors.New("assets.runWorkerFirst requires code to be set")
			}
		}
		if rawHH, ok := assetsObj["htmlHandling"]; ok && !isUnknown(rawHH) {
			s, ok := rawHH.(string)
			if !ok || !validHTMLHandling(s) {
				return errors.New("assets.htmlHandling must be auto-trailing-slash, drop-trailing-slash, force-trailing-slash, or none")
			}
		}
		if rawNFH, ok := assetsObj["notFoundHandling"]; ok && !isUnknown(rawNFH) {
			s, ok := rawNFH.(string)
			if !ok || !validNotFoundHandling(s) {
				return errors.New("assets.notFoundHandling must be none, single-page-application, or 404-page")
			}
		}
		if rawBinding, ok := assetsObj["binding"]; ok && !isUnknown(rawBinding) {
			if !codePresent {
				return errors.New("assets.binding requires code to be set")
			}
			binding, ok := rawBinding.(string)
			if !ok {
				return errors.New("assets.binding must be a string")
			}
			if err := claimName(binding, "assets.binding"); err != nil {
				return err
			}
		}
	}

	if !codePresent && !assetsPresent {
		return errors.New("Worker requires at least one of code or assets")
	}

	if rawVars, present := spec["vars"]; present && !isUnknown(rawVars) {
		parsed := objectValue(rawVars)
		if parsed == nil || len(parsed) > workerMaxVars {
			return fmt.Errorf("vars must be a string map of at most %d entries", workerMaxVars)
		}
		for name, rawVal := range parsed {
			if err := claimName(name, "vars"); err != nil {
				return err
			}
			if isUnknown(rawVal) {
				continue
			}
			val, ok := rawVal.(string)
			if !ok || !utf8.ValidString(val) || len(val) > workerMaxVarValueBytes || strings.ContainsRune(val, 0) {
				return fmt.Errorf("vars.%s must be a valid UTF-8 string of at most %d bytes without NUL", name, workerMaxVarValueBytes)
			}
		}
	}

	if rawSecrets, present := spec["requiredSecrets"]; present && !isUnknown(rawSecrets) {
		names, _, err := validatePartialNames(rawSecrets, 0, 64, "requiredSecrets", validSecretName)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := claimName(name, "requiredSecrets"); err != nil {
				return err
			}
		}
	}

	if rawBindings, present := spec["bindings"]; present && !isUnknown(rawBindings) {
		fields := make([]string, 0, len(workerBindingCategories))
		for _, cat := range workerBindingCategories {
			fields = append(fields, cat.field)
		}
		bindingsObj, err := closedObject(rawBindings, "bindings", fields...)
		if err != nil {
			return err
		}
		for _, cat := range workerBindingCategories {
			rawCat, ok := bindingsObj[cat.field]
			if !ok || rawCat == nil || isUnknown(rawCat) {
				continue
			}
			catMap := objectValue(rawCat)
			if catMap == nil || len(catMap) > workerMaxBindingsPerCategory {
				return fmt.Errorf("bindings.%s must be an object of at most %d entries", cat.field, workerMaxBindingsPerCategory)
			}
			if !codePresent && len(catMap) > 0 {
				return fmt.Errorf("bindings.%s requires code to be set", cat.field)
			}
			for bindName, refRaw := range catMap {
				if err := claimName(bindName, "bindings."+cat.field); err != nil {
					return err
				}
				if _, _, err := validatePartialRef(refRaw, fmt.Sprintf("bindings.%s.%s", cat.field, bindName)); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func sortedNames(items []any, field string, valid func(string) bool) ([]any, error) {
	seen := make(map[string]bool, len(items))
	names := make([]string, 0, len(items))
	for i, raw := range items {
		name, ok := raw.(string)
		if !ok || !valid(name) {
			return nil, fmt.Errorf("%s[%d] is invalid", field, i)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s contains duplicate name %q", field, name)
		}
		seen[name] = true
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]any, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out, nil
}
