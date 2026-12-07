package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/takos-inc/terraform-provider-edge/internal/edgev1"
)

var (
	_ basetypes.StringTypable                    = hostnameSemanticStringType{}
	_ basetypes.StringValuableWithSemanticEquals = hostnameSemanticStringValue{}
	_ planmodifier.String                        = hostnameSemanticPlanModifier{}
)

// hostnameSemanticStringType preserves the user's authored hostname spelling
// (case and optional trailing root dot) while comparing via
// edgev1.CanonicalCustomDomainHostname.
type hostnameSemanticStringType struct{ basetypes.StringType }

func (t hostnameSemanticStringType) Equal(other attr.Type) bool {
	otherType, ok := other.(hostnameSemanticStringType)
	return ok && t.StringType.Equal(otherType.StringType)
}

func (hostnameSemanticStringType) String() string { return "provider.hostnameSemanticStringType" }

func (t hostnameSemanticStringType) ValueFromString(_ context.Context, value basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return hostnameSemanticStringValue{StringValue: value}, nil
}

func (t hostnameSemanticStringType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	base, err := t.StringType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, err
	}
	stringValue, ok := base.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected Terraform value type %T; want basetypes.StringValue", base)
	}
	converted, diags := t.ValueFromString(ctx, stringValue)
	if diags.HasError() {
		return nil, fmt.Errorf("unexpected error converting StringValue to semantic hostname string: %v", diags)
	}
	return converted, nil
}

func (hostnameSemanticStringType) ValueType(context.Context) attr.Value {
	return hostnameSemanticStringValue{}
}

type hostnameSemanticStringValue struct{ basetypes.StringValue }

func (v hostnameSemanticStringValue) Equal(other attr.Value) bool {
	otherValue, ok := other.(hostnameSemanticStringValue)
	return ok && v.StringValue.Equal(otherValue.StringValue)
}

func (v hostnameSemanticStringValue) Type(context.Context) attr.Type {
	return hostnameSemanticStringType{}
}

func (v hostnameSemanticStringValue) StringSemanticEquals(_ context.Context, other basetypes.StringValuable) (bool, diag.Diagnostics) {
	otherValue, ok := other.(hostnameSemanticStringValue)
	if !ok {
		var diags diag.Diagnostics
		diags.AddError("Invalid hostname comparison", "Terraform supplied an unexpected value type for custom domain hostname comparison.")
		return false, diags
	}
	if v.IsNull() || v.IsUnknown() || otherValue.IsNull() || otherValue.IsUnknown() {
		return v.IsNull() && otherValue.IsNull() || v.IsUnknown() && otherValue.IsUnknown(), nil
	}
	left, leftOK := edgev1.CanonicalCustomDomainHostname(v.ValueString())
	right, rightOK := edgev1.CanonicalCustomDomainHostname(otherValue.ValueString())
	if !leftOK || !rightOK {
		return false, nil
	}
	return left == right, nil
}

type hostnameSemanticPlanModifier struct{}

func (hostnameSemanticPlanModifier) Description(context.Context) string {
	return "Preserve prior state value when planned hostname canonicalizes to the same DNS name."
}

func (m hostnameSemanticPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (hostnameSemanticPlanModifier) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}
	left, leftOK := edgev1.CanonicalCustomDomainHostname(req.StateValue.ValueString())
	right, rightOK := edgev1.CanonicalCustomDomainHostname(req.PlanValue.ValueString())
	if leftOK && rightOK && left == right {
		resp.PlanValue = req.StateValue
	}
}

func hostnameAttr(description string) schema.StringAttribute {
	return schema.StringAttribute{
		CustomType:    hostnameSemanticStringType{},
		Required:      true,
		PlanModifiers: []planmodifier.String{hostnameSemanticPlanModifier{}},
		Description:   description,
	}
}
