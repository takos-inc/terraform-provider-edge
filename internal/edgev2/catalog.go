// Package edgev2 defines the 11 Takoform Edge Forms 2.0.0 and 9 Meters 2.0.0
// for takoform.com/v1 Hosts.
package edgev2

import (
	"slices"
	"strings"
)

const (
	formBase  = "https://edge.forms.takoform.com/forms/"
	formV2    = "/2.0.0/"
	meterBase = "https://edge.forms.takoform.com/meters/"
	meterV2   = "/2.0.0"

	ActorNamespaceURL  = formBase + "ActorNamespace" + formV2
	ContainerURL       = formBase + "Container" + formV2
	CronTriggerURL     = formBase + "CronTrigger" + formV2
	CustomDomainURL    = formBase + "CustomDomain" + formV2
	KVNamespaceURL     = formBase + "KVNamespace" + formV2
	ObjectBucketURL    = formBase + "ObjectBucket" + formV2
	QueueURL           = formBase + "Queue" + formV2
	QueueConsumerURL   = formBase + "QueueConsumer" + formV2
	SQLiteDatabaseURL  = formBase + "SQLiteDatabase" + formV2
	SQLiteMigrationURL = formBase + "SQLiteMigration" + formV2
	WorkerURL          = formBase + "Worker" + formV2

	EdgeRequestsMeterURL              = meterBase + "edge-requests" + meterV2
	ComputeCPUMSMeterURL              = meterBase + "compute-cpu-ms" + meterV2
	ContainerMilliVCPUSecondsMeterURL = meterBase + "container-milli-vcpu-seconds" + meterV2
	ContainerMemoryMiBSecondsMeterURL = meterBase + "container-memory-mib-seconds" + meterV2
	ActorActiveMiBSecondsMeterURL     = meterBase + "actor-active-mib-seconds" + meterV2
	StorageByteSecondsMeterURL        = meterBase + "storage-byte-seconds" + meterV2
	StorageReadsMeterURL              = meterBase + "storage-reads" + meterV2
	StorageWritesMeterURL             = meterBase + "storage-writes" + meterV2
	EgressBytesMeterURL               = meterBase + "egress-bytes" + meterV2
)

var forms = [...]struct{ kind, url, terraformType string }{
	{"ActorNamespace", ActorNamespaceURL, "edge_actor_namespace"},
	{"Container", ContainerURL, "edge_container"},
	{"CronTrigger", CronTriggerURL, "edge_cron_trigger"},
	{"CustomDomain", CustomDomainURL, "edge_custom_domain"},
	{"KVNamespace", KVNamespaceURL, "edge_kv_namespace"},
	{"ObjectBucket", ObjectBucketURL, "edge_object_bucket"},
	{"Queue", QueueURL, "edge_queue"},
	{"QueueConsumer", QueueConsumerURL, "edge_queue_consumer"},
	{"SQLiteDatabase", SQLiteDatabaseURL, "edge_sqlite_database"},
	{"SQLiteMigration", SQLiteMigrationURL, "edge_sqlite_migration"},
	{"Worker", WorkerURL, "edge_worker"},
}

var meters = [...]string{
	EdgeRequestsMeterURL,
	ComputeCPUMSMeterURL,
	ContainerMilliVCPUSecondsMeterURL,
	ContainerMemoryMiBSecondsMeterURL,
	ActorActiveMiBSecondsMeterURL,
	StorageByteSecondsMeterURL,
	StorageReadsMeterURL,
	StorageWritesMeterURL,
	EgressBytesMeterURL,
}

// URLs returns all 11 Edge Form 2.0.0 URLs in catalog order.
func URLs() []string {
	out := make([]string, 0, len(forms))
	for _, form := range forms {
		out = append(out, form.url)
	}
	return out
}

// URLForKind returns the exact Edge Form 2.0.0 URL for a case-sensitive kind.
func URLForKind(kind string) (string, bool) {
	for _, form := range forms {
		if form.kind == kind {
			return form.url, true
		}
	}
	return "", false
}

// KindForURL returns the Form kind for an exact Edge Form 2.0.0 URL.
func KindForURL(url string) (string, bool) {
	for _, form := range forms {
		if form.url == url {
			return form.kind, true
		}
	}
	return "", false
}

// TerraformTypeName returns the typed Terraform resource name for a Form URL.
func TerraformTypeName(url string) (string, bool) {
	for _, form := range forms {
		if form.url == url {
			return form.terraformType, true
		}
	}
	return "", false
}

// TerraformTypeSuffix returns the type suffix without the "edge_" prefix.
func TerraformTypeSuffix(url string) (string, bool) {
	name, ok := TerraformTypeName(url)
	if !ok {
		return "", false
	}
	return strings.TrimPrefix(name, "edge_"), true
}

// MeterURLs returns all 9 Edge Meter 2.0.0 URLs in catalog order.
func MeterURLs() []string {
	return slices.Clone(meters[:])
}

// IsMeterURL reports whether url is a known Edge Meter 2.0.0 URL.
func IsMeterURL(url string) bool {
	return slices.Contains(meters[:], url)
}

// SupportsUpdate reports whether the exact Edge Form 2.0.0 supports in-place PUT updates.
func SupportsUpdate(formURL string) bool {
	switch formURL {
	case WorkerURL, CustomDomainURL, SQLiteMigrationURL, QueueURL, QueueConsumerURL, CronTriggerURL, ContainerURL:
		return true
	default:
		return false
	}
}
