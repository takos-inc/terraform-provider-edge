package edgev2

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	defaultLedgerTable           = "_takoform_migrations"
	defaultQueueRetentionSeconds = 345600
	defaultCustomDomainTLSMin    = "1.2"
)

var (
	uidRE           = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	digestRE        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	locationHintRE  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	ledgerTableRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	reservedClasses = strings.Fields("__proto__ arguments eval await break case catch class const continue debugger default delete do else enum export extends false finally for function if implements import in instanceof interface let new null package private protected public return static super switch this throw true try typeof var void while with yield")
)

// NormalizeSpec validates a closed desired spec for an Edge Form 2.0.0 and returns
// a fresh canonical object with defaults materialized and unordered sets sorted.
func NormalizeSpec(formURL string, spec map[string]any) (map[string]any, error) {
	if _, ok := KindForURL(formURL); !ok {
		return nil, fmt.Errorf("unsupported exact Form URL %q", formURL)
	}
	switch formURL {
	case KVNamespaceURL:
		if err := only(spec); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	case SQLiteDatabaseURL, ObjectBucketURL:
		return normalizeLocationHintSpec(spec)
	case SQLiteMigrationURL:
		return normalizeSQLiteMigrationSpec(spec)
	case CustomDomainURL:
		return normalizeCustomDomainSpec(spec)
	case QueueURL:
		return normalizeQueueSpec(spec)
	case QueueConsumerURL:
		return normalizeQueueConsumerSpec(spec)
	case CronTriggerURL:
		return normalizeCronTriggerSpec(spec)
	case ActorNamespaceURL:
		return normalizeActorNamespaceSpec(spec)
	case WorkerURL:
		return normalizeWorkerSpec(spec)
	case ContainerURL:
		return normalizeContainerSpec(spec)
	default:
		return nil, fmt.Errorf("missing spec normalizer for %s", formURL)
	}
}

func only(spec map[string]any, fields ...string) error {
	if spec == nil {
		return errors.New("expected a spec object")
	}
	for key := range spec {
		if !slices.Contains(fields, key) {
			return fmt.Errorf("unknown field %q", key)
		}
	}
	return nil
}

func objectValue(value any) map[string]any {
	switch value := value.(type) {
	case map[string]any:
		return value
	case map[string]string:
		if value != nil {
			object := make(map[string]any, len(value))
			for k, v := range value {
				object[k] = v
			}
			return object
		}
	}
	return nil
}

func closedObject(value any, field string, keys ...string) (map[string]any, error) {
	object := objectValue(value)
	if err := only(object, keys...); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return object, nil
}

func arrayValue(value any) []any {
	switch value := value.(type) {
	case []any:
		return value
	case []string:
		return asAnySlice(value)
	case []map[string]any:
		return asAnySlice(value)
	default:
		return nil
	}
}

func asAnySlice[T any](values []T) []any {
	if values == nil {
		return nil
	}
	result := make([]any, len(values))
	for i, value := range values {
		result[i] = value
	}
	return result
}

func array(value any, min, max int, field string) ([]any, error) {
	items := arrayValue(value)
	if items == nil || len(items) < min || len(items) > max {
		return nil, fmt.Errorf("%s must be an array of %d to %d elements", field, min, max)
	}
	return items, nil
}

func optionalArray(spec map[string]any, max int, field string) ([]any, error) {
	if value, present := spec[field]; present {
		return array(value, 0, max, field)
	}
	return []any{}, nil
}

func stringValue(value any, min, max int, field string) (string, error) {
	s, ok := value.(string)
	if !ok || !utf8.ValidString(s) {
		return "", fmt.Errorf("%s must be a valid Unicode string", field)
	}
	if length := utf8.RuneCountInString(s); length < min || length > max {
		return "", fmt.Errorf("%s must have %d to %d characters", field, min, max)
	}
	return s, nil
}

func number(value any) (float64, bool) {
	if n, ok := value.(json.Number); ok {
		raw := string(n)
		if !json.Valid([]byte(raw)) || strings.TrimSpace(raw) != raw {
			return 0, false
		}
		parsed, err := n.Float64()
		return parsed, err == nil && !math.IsInf(parsed, 0)
	}
	n := reflect.ValueOf(value)
	switch n.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(n.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(n.Uint()), true
	case reflect.Float32, reflect.Float64:
		f := n.Float()
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		return 0, false
	}
}

func integer(value any, min, max int, field string) (int, error) {
	n, ok := number(value)
	if !ok || n != math.Trunc(n) || n < float64(min) || n > float64(max) {
		return 0, fmt.Errorf("%s must be an integer from %d to %d", field, min, max)
	}
	return int(n), nil
}

func resourceRef(value any, field string) (map[string]any, error) {
	object, err := closedObject(value, field, "resourceUid")
	if err != nil {
		return nil, err
	}
	uid, ok := object["resourceUid"].(string)
	if !ok || !uidRE.MatchString(uid) {
		return nil, fmt.Errorf("%s.resourceUid must be an exact Resource UID", field)
	}
	return map[string]any{"resourceUid": uid}, nil
}

func normalizeLocationHintSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "locationHint"); err != nil {
		return nil, err
	}
	raw, present := spec["locationHint"]
	if !present || raw == nil {
		return map[string]any{}, nil
	}
	hint, ok := raw.(string)
	if !ok || !locationHintRE.MatchString(hint) {
		return nil, errors.New("locationHint must be 1 to 32 ASCII letters, digits, '.', '_', or '-'")
	}
	return map[string]any{"locationHint": hint}, nil
}

func normalizeSQLiteMigrationSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "database", "manifest", "ledgerTable"); err != nil {
		return nil, err
	}
	database, err := resourceRef(spec["database"], "database")
	if err != nil {
		return nil, err
	}
	manifest, err := normalizeManifestRef(spec["manifest"], "manifest")
	if err != nil {
		return nil, err
	}
	ledgerTable := defaultLedgerTable
	if raw, present := spec["ledgerTable"]; present && raw != nil {
		table, ok := raw.(string)
		if !ok || !ledgerTableRE.MatchString(table) {
			return nil, errors.New("ledgerTable must match ^[A-Za-z_][A-Za-z0-9_]{0,63}$")
		}
		ledgerTable = table
	}
	return map[string]any{
		"database":    database,
		"manifest":    manifest,
		"ledgerTable": ledgerTable,
	}, nil
}

func normalizeCustomDomainSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "hostname", "target", "tlsMinVersion"); err != nil {
		return nil, err
	}
	rawHost, ok := spec["hostname"].(string)
	if !ok {
		return nil, errors.New("hostname must be a public DNS hostname")
	}
	host, ok := CanonicalCustomDomainHostname(rawHost)
	if !ok {
		return nil, errors.New("hostname must be a public DNS hostname without reserved suffixes or IP literals")
	}
	target, err := resourceRef(spec["target"], "target")
	if err != nil {
		return nil, err
	}
	tlsMin := defaultCustomDomainTLSMin
	if rawTLS, present := spec["tlsMinVersion"]; present && rawTLS != nil {
		ver, ok := rawTLS.(string)
		if !ok || (ver != "1.2" && ver != "1.3") {
			return nil, errors.New("tlsMinVersion must be \"1.2\" or \"1.3\"")
		}
		tlsMin = ver
	}
	return map[string]any{
		"hostname":      host,
		"target":        target,
		"tlsMinVersion": tlsMin,
	}, nil
}

func normalizeQueueSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "messageRetentionSeconds"); err != nil {
		return nil, err
	}
	retention := defaultQueueRetentionSeconds
	if raw, present := spec["messageRetentionSeconds"]; present && raw != nil {
		var err error
		retention, err = integer(raw, 60, 1209600, "messageRetentionSeconds")
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"messageRetentionSeconds": retention}, nil
}

func normalizeQueueConsumerSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec,
		"queue", "worker", "deadLetterQueue",
		"maxBatchSize", "maxBatchTimeoutSeconds", "maxRetries", "retryDelaySeconds", "maxConcurrency",
	); err != nil {
		return nil, err
	}
	queue, err := resourceRef(spec["queue"], "queue")
	if err != nil {
		return nil, err
	}
	worker, err := resourceRef(spec["worker"], "worker")
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"queue":  queue,
		"worker": worker,
	}
	if rawDLQ, present := spec["deadLetterQueue"]; present && rawDLQ != nil {
		dlq, err := resourceRef(rawDLQ, "deadLetterQueue")
		if err != nil {
			return nil, err
		}
		if dlq["resourceUid"] == queue["resourceUid"] {
			return nil, errors.New("deadLetterQueue must not equal queue")
		}
		result["deadLetterQueue"] = dlq
	}

	defaults := [...]struct {
		field      string
		min, max   int
		defaultVal int
	}{
		{"maxBatchSize", 1, 100, 10},
		{"maxBatchTimeoutSeconds", 0, 60, 5},
		{"maxRetries", 0, 100, 3},
		{"retryDelaySeconds", 0, 43200, 0},
	}
	for _, d := range defaults {
		val := d.defaultVal
		if raw, present := spec[d.field]; present && raw != nil {
			val, err = integer(raw, d.min, d.max, d.field)
			if err != nil {
				return nil, err
			}
		}
		result[d.field] = val
	}
	if rawConc, present := spec["maxConcurrency"]; present && rawConc != nil {
		conc, err := integer(rawConc, 1, 100, "maxConcurrency")
		if err != nil {
			return nil, err
		}
		result["maxConcurrency"] = conc
	}
	return result, nil
}

func normalizeCronTriggerSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "worker", "cron"); err != nil {
		return nil, err
	}
	worker, err := resourceRef(spec["worker"], "worker")
	if err != nil {
		return nil, err
	}
	cronExpr, ok := spec["cron"].(string)
	if !ok || !isEdgeCron(cronExpr, nil) {
		return nil, errors.New("cron must be a valid 5-field UTC cron expression")
	}
	return map[string]any{"worker": worker, "cron": cronExpr}, nil
}

func normalizeActorNamespaceSpec(spec map[string]any) (map[string]any, error) {
	if err := only(spec, "className"); err != nil {
		return nil, err
	}
	className, ok := spec["className"].(string)
	if !ok || !jsIdentRE.MatchString(className) || slices.Contains(reservedClasses, className) {
		return nil, errors.New("className must be a valid exported JavaScript class identifier")
	}
	return map[string]any{"className": className}, nil
}

// RequiresReplace compares the immutable fields of two valid normalized specs.
func RequiresReplace(formURL string, prevSpec, nextSpec map[string]any) (bool, error) {
	before, err := NormalizeSpec(formURL, prevSpec)
	if err != nil {
		return false, fmt.Errorf("previous spec: %w", err)
	}
	after, err := NormalizeSpec(formURL, nextSpec)
	if err != nil {
		return false, fmt.Errorf("next spec: %w", err)
	}
	for field, value := range before {
		if SpecFieldRequiresReplace(formURL, field) && !reflect.DeepEqual(value, after[field]) {
			return true, nil
		}
	}
	for field := range after {
		if _, exists := before[field]; !exists && SpecFieldRequiresReplace(formURL, field) {
			return true, nil
		}
	}
	return false, nil
}

// SpecFieldRequiresReplace reports whether changing wire field forces resource replacement.
func SpecFieldRequiresReplace(formURL, field string) bool {
	switch formURL {
	case WorkerURL, QueueURL:
		return false
	case CustomDomainURL:
		return field == "hostname"
	case SQLiteMigrationURL:
		return field == "database" || field == "ledgerTable"
	case QueueConsumerURL:
		return field == "queue" || field == "worker"
	case CronTriggerURL:
		return field == "worker"
	case ContainerURL:
		return field == "exposure"
	default:
		// KVNamespace, SQLiteDatabase, ObjectBucket, ActorNamespace have update: false.
		return true
	}
}

// ValidateUpdate verifies whether nextSpec can be applied in place over prevSpec.
func ValidateUpdate(formURL string, prevSpec, nextSpec map[string]any) error {
	if !SupportsUpdate(formURL) {
		return errors.New("this Form does not support in-place updates")
	}
	replace, err := RequiresReplace(formURL, prevSpec, nextSpec)
	if err != nil {
		return err
	}
	if replace {
		return errors.New("an immutable spec field changed")
	}
	return nil
}
