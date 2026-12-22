package edgev2

import (
	"errors"
	"fmt"
	"slices"
)

type unknownValue struct{}

// Unknown is a sentinel for ValidatePartialSpec representing a plan-time value
// that is not yet known and must not fail static validation.
var Unknown any = unknownValue{}

func isUnknown(value any) bool {
	_, ok := value.(unknownValue)
	return ok
}

// ValidatePartialSpec validates all known scalar and structural invariants of a
// desired spec while tolerating Unknown placeholders for values not yet known at plan time.
func ValidatePartialSpec(formURL string, spec map[string]any) error {
	if _, ok := KindForURL(formURL); !ok {
		return fmt.Errorf("unsupported exact Form URL %q", formURL)
	}
	if spec == nil {
		return errors.New("expected a spec object")
	}
	switch formURL {
	case KVNamespaceURL:
		return only(spec)
	case SQLiteDatabaseURL, ObjectBucketURL:
		return validatePartialLocationHintSpec(spec)
	case SQLiteMigrationURL:
		return validatePartialSQLiteMigrationSpec(spec)
	case CustomDomainURL:
		return validatePartialCustomDomainSpec(spec)
	case QueueURL:
		return validatePartialQueueSpec(spec)
	case QueueConsumerURL:
		return validatePartialQueueConsumerSpec(spec)
	case CronTriggerURL:
		return validatePartialCronTriggerSpec(spec)
	case ActorNamespaceURL:
		return validatePartialActorNamespaceSpec(spec)
	case WorkerURL:
		return validatePartialWorkerSpec(spec)
	case ContainerURL:
		return validatePartialContainerSpec(spec)
	default:
		return fmt.Errorf("missing partial validator for %s", formURL)
	}
}

func validatePartialRef(value any, field string) (string, bool, error) {
	if isUnknown(value) {
		return "", false, nil
	}
	object, err := closedObject(value, field, "resourceUid")
	if err != nil {
		return "", false, err
	}
	raw := object["resourceUid"]
	if isUnknown(raw) {
		return "", false, nil
	}
	uid, ok := raw.(string)
	if !ok || !uidRE.MatchString(uid) {
		return "", false, fmt.Errorf("%s.resourceUid must be an exact Resource UID", field)
	}
	return uid, true, nil
}

func validatePartialNames(raw any, minLen, maxLen int, field string, valid func(string) bool) ([]string, bool, error) {
	items, err := array(raw, minLen, maxLen, field)
	if err != nil {
		return nil, false, err
	}
	seen := make(map[string]bool, len(items))
	names := make([]string, 0, len(items))
	allKnown := true
	for i, value := range items {
		if isUnknown(value) {
			allKnown = false
			continue
		}
		name, ok := value.(string)
		if !ok || !valid(name) {
			return nil, false, fmt.Errorf("%s[%d] is invalid", field, i)
		}
		if seen[name] {
			return nil, false, fmt.Errorf("%s contains duplicate names", field)
		}
		seen[name] = true
		names = append(names, name)
	}
	return names, allKnown, nil
}

func validatePartialLocationHintSpec(spec map[string]any) error {
	if err := only(spec, "locationHint"); err != nil {
		return err
	}
	if raw, present := spec["locationHint"]; present && raw != nil && !isUnknown(raw) {
		hint, ok := raw.(string)
		if !ok || !locationHintRE.MatchString(hint) {
			return errors.New("locationHint must be 1 to 32 ASCII letters, digits, '.', '_', or '-'")
		}
	}
	return nil
}

func validatePartialSQLiteMigrationSpec(spec map[string]any) error {
	if err := only(spec, "database", "manifest", "ledgerTable"); err != nil {
		return err
	}
	if _, _, err := validatePartialRef(spec["database"], "database"); err != nil {
		return err
	}
	if err := validatePartialManifestRef(spec["manifest"], "manifest"); err != nil {
		return err
	}
	if raw, present := spec["ledgerTable"]; present && raw != nil && !isUnknown(raw) {
		table, ok := raw.(string)
		if !ok || !ledgerTableRE.MatchString(table) {
			return errors.New("ledgerTable must match ^[A-Za-z_][A-Za-z0-9_]{0,63}$")
		}
	}
	return nil
}

func validatePartialCustomDomainSpec(spec map[string]any) error {
	if err := only(spec, "hostname", "target", "tlsMinVersion"); err != nil {
		return err
	}
	if !isUnknown(spec["hostname"]) {
		rawHost, ok := spec["hostname"].(string)
		if !ok {
			return errors.New("hostname must be a public DNS hostname")
		}
		if _, ok := CanonicalCustomDomainHostname(rawHost); !ok {
			return errors.New("hostname must be a public DNS hostname without reserved suffixes or IP literals")
		}
	}
	if _, _, err := validatePartialRef(spec["target"], "target"); err != nil {
		return err
	}
	if rawTLS, present := spec["tlsMinVersion"]; present && rawTLS != nil && !isUnknown(rawTLS) {
		ver, ok := rawTLS.(string)
		if !ok || (ver != "1.2" && ver != "1.3") {
			return errors.New("tlsMinVersion must be \"1.2\" or \"1.3\"")
		}
	}
	return nil
}

func validatePartialQueueSpec(spec map[string]any) error {
	if err := only(spec, "messageRetentionSeconds"); err != nil {
		return err
	}
	if raw, present := spec["messageRetentionSeconds"]; present && raw != nil && !isUnknown(raw) {
		if _, err := integer(raw, 60, 1209600, "messageRetentionSeconds"); err != nil {
			return err
		}
	}
	return nil
}

func validatePartialQueueConsumerSpec(spec map[string]any) error {
	if err := only(spec,
		"queue", "worker", "deadLetterQueue",
		"maxBatchSize", "maxBatchTimeoutSeconds", "maxRetries", "retryDelaySeconds", "maxConcurrency",
	); err != nil {
		return err
	}
	queueUID, queueKnown, err := validatePartialRef(spec["queue"], "queue")
	if err != nil {
		return err
	}
	if _, _, err := validatePartialRef(spec["worker"], "worker"); err != nil {
		return err
	}
	if rawDLQ, present := spec["deadLetterQueue"]; present && rawDLQ != nil && !isUnknown(rawDLQ) {
		dlqUID, dlqKnown, err := validatePartialRef(rawDLQ, "deadLetterQueue")
		if err != nil {
			return err
		}
		if queueKnown && dlqKnown && dlqUID == queueUID {
			return errors.New("deadLetterQueue must not equal queue")
		}
	}
	bounds := [...]struct {
		field    string
		min, max int
	}{
		{"maxBatchSize", 1, 100},
		{"maxBatchTimeoutSeconds", 0, 60},
		{"maxRetries", 0, 100},
		{"retryDelaySeconds", 0, 43200},
		{"maxConcurrency", 1, 100},
	}
	for _, b := range bounds {
		if raw, present := spec[b.field]; present && raw != nil && !isUnknown(raw) {
			if _, err := integer(raw, b.min, b.max, b.field); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePartialCronTriggerSpec(spec map[string]any) error {
	if err := only(spec, "worker", "cron"); err != nil {
		return err
	}
	if _, _, err := validatePartialRef(spec["worker"], "worker"); err != nil {
		return err
	}
	if !isUnknown(spec["cron"]) {
		cronExpr, ok := spec["cron"].(string)
		if !ok || !isEdgeCron(cronExpr, nil) {
			return errors.New("cron must be a valid 5-field UTC cron expression")
		}
	}
	return nil
}

func validatePartialActorNamespaceSpec(spec map[string]any) error {
	if err := only(spec, "className"); err != nil {
		return err
	}
	if !isUnknown(spec["className"]) {
		className, ok := spec["className"].(string)
		if !ok || !jsIdentRE.MatchString(className) || slices.Contains(reservedClasses, className) {
			return errors.New("className must be a valid exported JavaScript class identifier")
		}
	}
	return nil
}
