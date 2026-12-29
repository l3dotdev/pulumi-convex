package resources

import (
	"errors"
	"math"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi-go-provider/infer"
)

// BooleanSetting distinguishes an explicit override/reset from an unmanaged nil.
type BooleanSetting string

const (
	DefaultSetting  BooleanSetting = "default"
	EnabledSetting  BooleanSetting = "enabled"
	DisabledSetting BooleanSetting = "disabled"
)

func (BooleanSetting) Values() []infer.EnumValue[BooleanSetting] {
	return []infer.EnumValue[BooleanSetting]{
		{Name: "Default", Value: DefaultSetting}, {Name: "Enabled", Value: EnabledSetting},
		{Name: "Disabled", Value: DisabledSetting},
	}
}

type ExpirationMode string

const (
	ExpirationAt    ExpirationMode = "at"
	ExpirationNever ExpirationMode = "never"
)

func (ExpirationMode) Values() []infer.EnumValue[ExpirationMode] {
	return []infer.EnumValue[ExpirationMode]{
		{Name: "At", Value: ExpirationAt}, {Name: "Never", Value: ExpirationNever},
	}
}

type DeploymentExpiration struct {
	Mode ExpirationMode `pulumi:"mode"`
	At   *float64       `pulumi:"at,optional"`
}

func (expiration *DeploymentExpiration) Annotate(a infer.Annotator) {
	a.Describe(&expiration.Mode, "at requires an exact integer millisecond timestamp; never explicitly clears expiration. Omit the entire expiration input to leave it unmanaged.")
	a.Describe(&expiration.At, "Required only with mode at. Convex requires at least 30 minutes in the future and applies team retention entitlements; the API validates those time-relative limits.")
}

func booleanSetting(value *bool) *BooleanSetting {
	mode := DefaultSetting
	if value != nil {
		mode = DisabledSetting
		if *value {
			mode = EnabledSetting
		}
	}
	return &mode
}

func booleanOverride(mode *BooleanSetting) nullable.Nullable[bool] {
	if mode == nil {
		return nil
	}
	switch *mode {
	case DefaultSetting:
		return nullable.NewNullNullable[bool]()
	case EnabledSetting:
		return nullable.NewNullableWithValue(true)
	case DisabledSetting:
		return nullable.NewNullableWithValue(false)
	default:
		return nil // Unknown preview values are never converted into overrides.
	}
}

func validBooleanSetting(mode BooleanSetting) bool {
	return mode == DefaultSetting || mode == EnabledSetting || mode == DisabledSetting
}

func validateDeploymentSettings(args DeploymentArgs) error {
	if !api.DeploymentType(args.DeploymentType).Valid() {
		return errors.New("deployment type must be dev, prod, preview, or custom")
	}
	if args.Region != nil && !api.RegionName(*args.Region).Valid() {
		return errors.New("region must be in the pinned Management API")
	}
	if args.Reference != nil {
		if err := validateReference(*args.Reference); err != nil {
			return err
		}
	}
	for _, mode := range []*BooleanSetting{args.DashboardEditConfirmation, args.SendLogsToClient} {
		if mode != nil && !validBooleanSetting(*mode) {
			return errors.New("boolean setting must be default, enabled, or disabled")
		}
	}
	return validateExpiration(args.Expiration)
}

func validateExpiration(value *DeploymentExpiration) error {
	if value == nil {
		return nil
	}
	switch value.Mode {
	case ExpirationAt:
		if value.At == nil || math.IsNaN(*value.At) || math.IsInf(*value.At, 0) ||
			math.Trunc(*value.At) != *value.At || *value.At < 0 || *value.At > 1<<53-1 {
			return errors.New("mode at requires an exact nonnegative integer millisecond timestamp within JavaScript's safe range")
		}
	case ExpirationNever:
		if value.At != nil {
			return errors.New("mode never conflicts with an at timestamp")
		}
	default:
		return errors.New("expiration mode must be at or never")
	}
	return nil
}

func expirationOverride(value *DeploymentExpiration) nullable.Nullable[int64] {
	if value == nil {
		return nil
	}
	if value.Mode == ExpirationNever {
		return nullable.NewNullNullable[int64]()
	}
	return nullable.NewNullableWithValue(int64(*value.At))
}

func equalExpiration(a, b *DeploymentExpiration) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Mode == b.Mode && equalOptional(a.At, b.At)
}

func deploymentPatch(args DeploymentArgs, state DeploymentState) api.PlatformUpdateDeploymentArgs {
	body := api.PlatformUpdateDeploymentArgs{}
	if args.DeploymentType != state.DeploymentType {
		body.DeploymentType = nullable.NewNullableWithValue(api.DeploymentType(args.DeploymentType))
		if args.IsDefault != nil {
			body.IsDefault = nullable.NewNullableWithValue(*args.IsDefault)
		}
	}
	if args.Class != nil && !equalOptional(args.Class, state.Class) {
		body.Class = nullable.NewNullableWithValue(*args.Class)
	}
	if args.Reference != nil && !equalOptional(args.Reference, state.Reference) {
		body.Reference = nullable.NewNullableWithValue(*args.Reference)
	}
	if args.IsDefault != nil && !equalOptional(args.IsDefault, state.IsDefault) {
		body.IsDefault = nullable.NewNullableWithValue(*args.IsDefault)
	}
	if args.DashboardEditConfirmation != nil && !equalOptional(args.DashboardEditConfirmation, state.DashboardEditConfirmation) {
		body.DashboardEditConfirmation = booleanOverride(args.DashboardEditConfirmation)
	}
	if args.SendLogsToClient != nil && !equalOptional(args.SendLogsToClient, state.SendLogsToClient) {
		body.SendLogsToClient = booleanOverride(args.SendLogsToClient)
	}
	if args.Expiration != nil && !equalExpiration(args.Expiration, state.Expiration) {
		body.ExpiresAt = expirationOverride(args.Expiration)
	}
	return body
}

func hasDeploymentPatch(body api.PlatformUpdateDeploymentArgs) bool {
	return body.DeploymentType.IsSpecified() || body.Class.IsSpecified() || body.Reference.IsSpecified() ||
		body.IsDefault.IsSpecified() || body.DashboardEditConfirmation.IsSpecified() ||
		body.SendLogsToClient.IsSpecified() || body.ExpiresAt.IsSpecified()
}

func plannedDeploymentState(args DeploymentArgs, state DeploymentState) DeploymentState {
	state.AllowProjectTransfer = args.AllowProjectTransfer
	state.ProjectID, state.DeploymentType = args.ProjectID, args.DeploymentType
	if args.Region != nil {
		state.Region = args.Region
	}
	if args.Class != nil {
		state.Class = args.Class
	}
	if args.Reference != nil {
		state.Reference = args.Reference
	}
	if args.IsDefault != nil {
		state.IsDefault = args.IsDefault
	}
	if args.DashboardEditConfirmation != nil {
		state.DashboardEditConfirmation = args.DashboardEditConfirmation
		state.DashboardEditConfirmationOverride = management.OptionalQuery(booleanOverride(args.DashboardEditConfirmation))
	}
	if args.SendLogsToClient != nil {
		state.SendLogsToClient = args.SendLogsToClient
		state.SendLogsToClientOverride = management.OptionalQuery(booleanOverride(args.SendLogsToClient))
	}
	if args.Expiration != nil {
		state.Expiration = args.Expiration
		state.ExpiresAt = args.Expiration.At
	}
	return state
}
