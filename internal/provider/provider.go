// Package provider wires all 18 frozen Takoform Edge Forms 1.0.0 onto the
// shared Takoform v1 provider SDK (takoform-provider-sdk-go/tfprovider).
package provider

import (
	"net/http"

	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"

	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"
)

const (
	providerTypeName = "edge"
	providerDesc     = "Manage all 18 Takoform Edge Forms 1.0.0 (edge.forms.takoform.com) on any compatible Takoform v1 (takoform.com/v1) Host."
	providerMDDesc   = "Manage all 18 Takoform Edge Forms `1.0.0` (`edge.forms.takoform.com`) on any compatible Takoform v1 (`takoform.com/v1`) Host."
)

func providerSpec(version string) tfprovider.ProviderSpec {
	return tfprovider.ProviderSpec{
		TypeName:               providerTypeName,
		Version:                version,
		Description:            providerDesc,
		MarkdownDescription:    providerMDDesc,
		Forms:                  edgeForms(),
		IncludeGenericResource: false,
		IncludeDataSources:     false,
	}
}

// New returns the Terraform Plugin Framework provider factory for takos-inc/edge
// using the SDK's hardened default HTTP client.
func New(version string) func() fwprovider.Provider {
	return tfprovider.New(providerSpec(version))
}

// NewWithHTTPClient returns the Terraform Plugin Framework provider factory
// using a custom HTTP client (primarily for unit and integration tests).
func NewWithHTTPClient(version string, httpClient *http.Client) func() fwprovider.Provider {
	return tfprovider.NewWithHTTPClient(providerSpec(version), httpClient)
}
