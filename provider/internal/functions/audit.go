package functions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type AuditActorKind string

func (AuditActorKind) Values() []infer.EnumValue[AuditActorKind] {
	return []infer.EnumValue[AuditActorKind]{{Name: "System", Value: "system"}, {Name: "Member", Value: "member"}, {Name: "Token", Value: "token"}, {Name: "Integration", Value: "integration"}}
}

type AuditActorInfo struct {
	Kind     AuditActorKind `pulumi:"kind"`
	MemberID *string        `pulumi:"memberId,optional"`
	TokenID  *string        `pulumi:"tokenId,optional"`
	ClientID *string        `pulumi:"clientId,optional"`
}
type AuditEventInfo struct {
	TeamID          string         `pulumi:"teamId"`
	Actor           AuditActorInfo `pulumi:"actor"`
	Action          string         `pulumi:"action"`
	CreateTime      float64        `pulumi:"createTime"`
	MetadataJSON    string         `pulumi:"metadataJson" provider:"secret"`
	ClientIP        *string        `pulumi:"clientIp,optional" provider:"secret"`
	ClientUserAgent *string        `pulumi:"clientUserAgent,optional" provider:"secret"`
}

func (event *AuditEventInfo) Annotate(a infer.Annotator) {
	a.Describe(&event.MetadataJSON, "Secret compact JSON text preserving arbitrary metadata and exact number lexemes without float64 ID loss. JSON null remains the text 'null'. Use Output calls or explicitly wrap Promise results with pulumi.secret; do not log unwrapped metadata.")
}

type ListAuditLogEventsArgs struct {
	TeamArgs
	PageArgs
	From     float64 `pulumi:"from"`
	To       float64 `pulumi:"to"`
	MemberID *string `pulumi:"memberId,optional"`
	Action   *string `pulumi:"action,optional"`
}

func (args *ListAuditLogEventsArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.From, "Required exact-integer milliseconds since epoch, within JavaScript's safe integer range; must not exceed to.")
	a.Describe(&args.To, "Required exact-integer end timestamp. No implicit wall-clock default or fabricated window.")
	a.Describe(&args.Action, "Optional exact pinned audit action name; unknown names and wildcard filters are rejected before querying.")
}

type AuditEventsPage struct {
	Items      []AuditEventInfo `pulumi:"items"`
	Pagination Pagination       `pulumi:"pagination"`
}
type ListAuditLogEvents struct{}

// The pinned metadata schema is arbitrary JSON. Keep its original number
// lexemes rather than decoding api.Value through interface{} / float64.
// Management.Call still validates this whole body against the pinned contract.
type auditEventWire struct {
	TeamID          int64                           `json:"teamId"`
	Actor           api.AuditLogActor               `json:"actor"`
	Action          api.AuditLogEventResponseAction `json:"action"`
	CreateTime      int64                           `json:"createTime"`
	Metadata        json.RawMessage                 `json:"metadata"`
	ClientIP        *string                         `json:"clientIp"`
	ClientUserAgent *string                         `json:"clientUserAgent"`
}
type auditEventsWire struct {
	Items      []auditEventWire       `json:"items"`
	Pagination api.PaginationMetadata `json:"pagination"`
}

func (fn *ListAuditLogEvents) Annotate(a infer.Annotator) {
	a.SetToken("index", "listAuditLogEvents")
	a.Describe(&fn, "Read one team audit page in an explicit time range with optional member/action filters. Pinned PAT/team-token access (not OAuth); API permissions/entitlements remain authoritative. Preserves system/member/token/integration actors. Metadata, client IP and user agent are secret outputs; prefer Output calls or explicitly wrap Promise results with pulumi.secret.")
}

func (*ListAuditLogEvents) Invoke(ctx context.Context, request infer.FunctionRequest[ListAuditLogEventsArgs]) (infer.FunctionResponse[AuditEventsPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[AuditEventsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[AuditEventsPage]{}, err
	}
	from, err := queryTimestamp(args.From)
	if err != nil {
		return infer.FunctionResponse[AuditEventsPage]{}, err
	}
	to, err := queryTimestamp(args.To)
	if err != nil {
		return infer.FunctionResponse[AuditEventsPage]{}, err
	}
	if from > to {
		return infer.FunctionResponse[AuditEventsPage]{}, errors.New("audit from must not exceed to")
	}
	member, err := optionalID(args.MemberID)
	if err != nil {
		return infer.FunctionResponse[AuditEventsPage]{}, err
	}
	var action *api.ListAuditLogEventsParamsAction
	if args.Action != nil {
		value := api.ListAuditLogEventsParamsAction(*args.Action)
		if !value.Valid() {
			return infer.FunctionResponse[AuditEventsPage]{}, errors.New("unsupported audit action filter")
		}
		action = &value
	}
	return query(ctx, "GET /teams/{team_id}/list_audit_log_events", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListAuditLogEvents(ctx, team, &api.ListAuditLogEventsParams{From: from, To: to, MemberID: member, Action: action, Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote auditEventsWire) (AuditEventsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return AuditEventsPage{}, err
		}
		items, err := convertItems(remote.Items, func(event auditEventWire) (AuditEventInfo, error) {
			if event.TeamID != team {
				return AuditEventInfo{}, errors.New("audit event returned a different team association")
			}
			return auditEventInfo(event)
		})
		return AuditEventsPage{Items: items, Pagination: page}, err
	})
}

func queryTimestamp(value float64) (int64, error) {
	const maximum = 1<<53 - 1
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < -maximum || value > maximum {
		return 0, errors.New("audit timestamp must be an exact integer within JavaScript's safe range")
	}
	return int64(value), nil
}

func auditEventInfo(remote auditEventWire) (AuditEventInfo, error) {
	team, err := identity.FormatInteger(remote.TeamID)
	if err != nil {
		return AuditEventInfo{}, err
	}
	created, err := identity.SafeTimestamp(remote.CreateTime)
	if err != nil {
		return AuditEventInfo{}, err
	}
	actor, err := auditActorInfo(remote.Actor)
	if err != nil {
		return AuditEventInfo{}, err
	}
	var metadata bytes.Buffer
	if json.Compact(&metadata, remote.Metadata) != nil {
		return AuditEventInfo{}, errors.New("audit event contains invalid JSON metadata")
	}
	return AuditEventInfo{TeamID: team, Actor: actor, Action: string(remote.Action), CreateTime: created, MetadataJSON: metadata.String(), ClientIP: remote.ClientIP, ClientUserAgent: remote.ClientUserAgent}, nil
}

func auditActorInfo(remote api.AuditLogActor) (AuditActorInfo, error) {
	data, err := remote.MarshalJSON()
	if err != nil {
		return AuditActorInfo{}, errors.New("cannot decode audit actor")
	}
	var header struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(data, &header) != nil {
		return AuditActorInfo{}, errors.New("cannot decode audit actor discriminator")
	}
	result := AuditActorInfo{Kind: AuditActorKind(header.Kind)}
	switch header.Kind {
	case "system":
		return result, nil
	case "member":
		value, err := remote.AsAuditLogActor1()
		if err != nil {
			return AuditActorInfo{}, errors.New("cannot decode member audit actor")
		}
		result.MemberID, err = publicID(&value.MemberID)
		return result, err
	case "token":
		value, err := remote.AsAuditLogActor2()
		if err != nil {
			return AuditActorInfo{}, errors.New("cannot decode token audit actor")
		}
		result.TokenID, err = publicID(&value.TokenID)
		if err != nil {
			return AuditActorInfo{}, err
		}
		result.MemberID, err = publicID(management.OptionalQuery(value.MemberID))
		result.ClientID = management.OptionalQuery(value.ClientID)
		return result, err
	case "integration":
		value, err := remote.AsAuditLogActor3()
		if err != nil {
			return AuditActorInfo{}, errors.New("cannot decode integration audit actor")
		}
		result.ClientID = &value.ClientID
		return result, nil
	default:
		return AuditActorInfo{}, errors.New("unsupported audit actor variant")
	}
}
