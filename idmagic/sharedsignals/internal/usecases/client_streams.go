package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// 受信側の要求の上限 (REQ-SHAREDSIGNALS-023、REQ-SHAREDSIGNALS-024、REQ-SHAREDSIGNALS-025)。
const (
	maxEventsRequested    = 100
	maxEventURILength     = 2048
	maxClientTextLength   = 1024
	maxAuthorizationBytes = 4096
	// DeliveryMethodPush は RFC 8935 の Push を表す URI である。
	DeliveryMethodPush = "urn:ietf:rfc:8935"
)

// ClientDelivery は受信側が指定した配送の設定である。
type ClientDelivery struct {
	Method        string
	EndpointURL   string
	Authorization *string
}

// ClientStream は、登録済みのクライアントが作ったストリームと、その配送の設定である。
type ClientStream struct {
	Stream *ssdomain.SsfStream
	Config *ssdomain.SsfTransmitterConfig
}

// EventsDelivered は、ストリームで送る種類の URI を返す。
func (s ClientStream) EventsDelivered() []string { return eventTypeURIs(s.Stream.EventTypes) }

// SupportedEventURIs は、IdMagic が送る種類の URI を返す。
func SupportedEventURIs() []string { return eventTypeURIs(ssdomain.TransmittableEventTypes) }

func eventTypeURIs(types []ssdomain.CaepEventType) []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = caepEventTypeURI(t)
	}
	return out
}

// CreateClientStreamInput は受信側によるストリームの作成の要求である。
type CreateClientStreamInput struct {
	EventsRequested []string
	Delivery        *ClientDelivery
	Description     string
}

// CreateClientStream は、クライアントのただ一つのストリームを作る。aud はクライアントの client_id にする。
func CreateClientStream(ctx context.Context, deps AdminStreamDeps, clientID string, in CreateClientStreamInput, now time.Time) (*ClientStream, error) {
	tenantID := tenantports.TenantID(ctx)
	stream := &ssdomain.SsfStream{TenantID: tenantID, ClientID: clientID}
	if err := applyEventsRequested(stream, in.EventsRequested); err != nil {
		return nil, err
	}
	if err := applyDescription(stream, in.Description); err != nil {
		return nil, err
	}
	config := &ssdomain.SsfTransmitterConfig{Audience: clientID, MaxDeliveryAttempts: ssdomain.DefaultMaxDeliveryAttempts}
	if err := checkDelivery(ctx, deps, in.Delivery); err != nil {
		return nil, err
	}
	applyDelivery(config, in.Delivery)
	// 上限の枠を取る前に確かめる。並行した作成は保存先の一意制約が拒む。
	if _, err := findClientStream(ctx, deps, clientID); !errors.Is(err, ErrStreamNotFound) {
		if err != nil {
			return nil, err
		}
		return nil, ssdomain.ErrClientStreamExists
	}
	if err := registerTransmitterStream(ctx, deps, stream, config, now); err != nil {
		return nil, err
	}
	return &ClientStream{Stream: stream, Config: config}, nil
}

// findClientStream はクライアントのただ一つのストリームを返す。なければ ErrStreamNotFound を返す。
func findClientStream(ctx context.Context, deps AdminStreamDeps, clientID string) (*ssdomain.SsfStream, error) {
	streams, err := deps.StreamRepo.ListAll(ctx, tenantports.TenantID(ctx))
	if err != nil {
		return nil, err
	}
	for _, stream := range streams {
		if clientID != "" && stream.ClientID == clientID {
			return stream, nil
		}
	}
	return nil, ErrStreamNotFound
}

// ownedStream は、クライアントが作った streamID のストリームを返す。ほかの者のストリームは存在しないものとして扱う。
func ownedStream(ctx context.Context, deps AdminStreamDeps, clientID, streamID string) (*ssdomain.SsfStream, error) {
	stream, err := findClientStream(ctx, deps, clientID)
	if err != nil {
		return nil, err
	}
	if stream.ID != streamID {
		return nil, ErrStreamNotFound
	}
	return stream, nil
}

func withConfig(ctx context.Context, deps AdminStreamDeps, stream *ssdomain.SsfStream) (*ClientStream, error) {
	config, err := deps.TransmitterConfigRepo.FindByStream(ctx, stream.TenantID, stream.ID)
	if err != nil {
		return nil, err
	}
	if config == nil {
		// 設定はストリームの削除に連鎖して消えるので、先に読んだストリームが消えていないかを確かめる。
		if current, err := deps.StreamRepo.FindByID(ctx, stream.TenantID, stream.ID); err != nil {
			return nil, err
		} else if current == nil {
			return nil, ErrStreamNotFound
		}
		return nil, errMissingTransmitterConfig
	}
	return &ClientStream{Stream: stream, Config: config}, nil
}

// ListClientStreams は、クライアントのストリームを返す。持たなければ空である。
func ListClientStreams(ctx context.Context, deps AdminStreamDeps, clientID string) ([]*ClientStream, error) {
	stream, err := findClientStream(ctx, deps, clientID)
	if errors.Is(err, ErrStreamNotFound) {
		return []*ClientStream{}, nil
	}
	if err != nil {
		return nil, err
	}
	found, err := withConfig(ctx, deps, stream)
	if err != nil {
		return nil, err
	}
	return []*ClientStream{found}, nil
}

func GetClientStream(ctx context.Context, deps AdminStreamDeps, clientID, streamID string) (*ClientStream, error) {
	stream, err := ownedStream(ctx, deps, clientID, streamID)
	if err != nil {
		return nil, err
	}
	return withConfig(ctx, deps, stream)
}

// ChangeClientStreamInput は受信側による更新か置換の要求である。nil は要求に含まれないことを表す。
type ChangeClientStreamInput struct {
	StreamID string
	// Replace は PUT の置換である。省いた description を消し、delivery と events_requested を必ず求める。
	Replace         bool
	EventsRequested *[]string
	Delivery        *ClientDelivery
	Description     *string
	// 次は送信側の項目で、含めるなら現在の値と一致しなければならない。
	Issuer                  *string
	Audience                *[]string
	EventsSupported         *[]string
	EventsDelivered         *[]string
	MinVerificationInterval *int64
}

func ChangeClientStream(ctx context.Context, deps AdminStreamDeps, clientID, issuer string, in ChangeClientStreamInput, now time.Time) (*ClientStream, error) {
	current, err := GetClientStream(ctx, deps, clientID, in.StreamID)
	if err != nil {
		return nil, err
	}
	if err := checkTransmitterSupplied(current, issuer, in); err != nil {
		return nil, err
	}
	if in.EventsRequested == nil && in.Replace {
		return nil, &InvalidStreamRequestError{Detail: "events_requested is required."}
	}
	changesDelivery := in.Delivery != nil || in.Replace
	if changesDelivery {
		// 配送先の検査は名前解決を伴うので、行を固定する前に済ませる。
		if err := checkDelivery(ctx, deps, in.Delivery); err != nil {
			return nil, err
		}
	}
	tenantID := current.Stream.TenantID
	stream, err := deps.StreamRepo.Update(ctx, tenantID, in.StreamID, func(stream *ssdomain.SsfStream) error {
		if in.EventsRequested != nil {
			if err := applyEventsRequested(stream, *in.EventsRequested); err != nil {
				return err
			}
		}
		if in.Description != nil {
			if err := applyDescription(stream, *in.Description); err != nil {
				return err
			}
		} else if in.Replace {
			stream.Description = ""
		}
		stream.UpdatedAt = &now
		return nil
	})
	if err != nil {
		return nil, err
	}
	if stream == nil {
		return nil, ErrStreamNotFound
	}
	config := current.Config
	if changesDelivery {
		config, err = deps.TransmitterConfigRepo.Update(ctx, tenantID, in.StreamID, func(config *ssdomain.SsfTransmitterConfig) error {
			applyDelivery(config, in.Delivery)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if config == nil {
			return nil, ErrStreamNotFound
		}
	}
	if err := emit(deps.Emit, &ssdomain.SsfStreamUpdated{At: now, TenantID: tenantID, StreamID: stream.ID}); err != nil {
		return nil, err
	}
	return &ClientStream{Stream: stream, Config: config}, nil
}

func checkTransmitterSupplied(current *ClientStream, issuer string, in ChangeClientStreamInput) error {
	switch {
	case in.Issuer != nil && *in.Issuer != issuer:
		return &InvalidStreamRequestError{Detail: "iss does not match the stream."}
	case in.Audience != nil && !sameSet(*in.Audience, []string{current.Config.Audience}):
		return &InvalidStreamRequestError{Detail: "aud does not match the stream."}
	case in.EventsSupported != nil && !sameSet(*in.EventsSupported, SupportedEventURIs()):
		return &InvalidStreamRequestError{Detail: "events_supported does not match the stream."}
	case in.EventsDelivered != nil && !sameSet(*in.EventsDelivered, current.EventsDelivered()):
		return &InvalidStreamRequestError{Detail: "events_delivered does not match the stream."}
	case in.MinVerificationInterval != nil && *in.MinVerificationInterval != int64(ssdomain.VerificationInterval/time.Second):
		return &InvalidStreamRequestError{Detail: "min_verification_interval does not match the stream."}
	}
	return nil
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

// applyEventsRequested は要求を受け取ったまま残し、そのうち IdMagic が送る種類だけを購読する。
func applyEventsRequested(stream *ssdomain.SsfStream, requested []string) error {
	if len(requested) > maxEventsRequested || slices.ContainsFunc(requested, func(uri string) bool { return len(uri) > maxEventURILength }) {
		return &InvalidStreamRequestError{Detail: "events_requested is too large."}
	}
	delivered := []ssdomain.CaepEventType{}
	for _, t := range ssdomain.TransmittableEventTypes {
		if slices.Contains(requested, caepEventTypeURI(t)) {
			delivered = append(delivered, t)
		}
	}
	if len(delivered) == 0 {
		return &InvalidStreamRequestError{Detail: "events_requested contains no supported event type."}
	}
	stream.EventsRequested, stream.EventTypes = slices.Clone(requested), delivered
	return nil
}

func applyDescription(stream *ssdomain.SsfStream, description string) error {
	if utf8.RuneCountInString(description) > maxClientTextLength {
		return &InvalidStreamRequestError{Detail: "description is too long."}
	}
	stream.Description = description
	return nil
}

// checkDelivery は受信側が指定した配送の設定を検査する。
func checkDelivery(ctx context.Context, deps AdminStreamDeps, delivery *ClientDelivery) error {
	if delivery == nil || delivery.Method != DeliveryMethodPush {
		return &InvalidStreamRequestError{Detail: "delivery.method must be " + DeliveryMethodPush + "."}
	}
	if !strings.HasPrefix(delivery.EndpointURL, "https://") || checkDeliveryEndpoint(ctx, deps, delivery.EndpointURL) != nil {
		return &InvalidStreamRequestError{Detail: "delivery.endpoint_url must be a public https URL."}
	}
	if authorization := delivery.Authorization; authorization != nil &&
		(len(*authorization) > maxAuthorizationBytes || strings.ContainsFunc(*authorization, unicode.IsControl)) {
		return &InvalidStreamRequestError{Detail: "delivery.authorization_header is not a valid header value."}
	}
	return nil
}

// applyDelivery は、検査した配送の設定へ差し替える。authorization_header の省略は、配送先が同じなら今の値を保ち、
// 変わるなら消す。前の宛先の資格情報を新しい宛先へ送らないためである。
func applyDelivery(config *ssdomain.SsfTransmitterConfig, delivery *ClientDelivery) {
	if delivery.Authorization != nil || config.DeliveryEndpoint != delivery.EndpointURL {
		config.DeliveryAuthorization = delivery.Authorization
	}
	config.DeliveryEndpoint = delivery.EndpointURL
}

// DeleteClientStream は、管理者が止めていないストリームを削除する。
func DeleteClientStream(ctx context.Context, deps AdminStreamDeps, clientID, streamID string, now time.Time) error {
	stream, err := ownedStream(ctx, deps, clientID, streamID)
	if err != nil {
		return err
	}
	// 付随する設定と配送は、ストリームの行の削除に連鎖して消える。設定を先に消すと、管理者の停止で
	// 削除できなかったストリームが設定を失う。
	deleted, err := deps.StreamRepo.DeleteUnlessHeld(ctx, stream.TenantID, stream.ID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrStreamHeld
	}
	releaseStreamQuota(ctx, deps, stream.TenantID)
	return emit(deps.Emit, &ssdomain.SsfStreamDeleted{At: now, TenantID: stream.TenantID, StreamID: stream.ID})
}

// GetClientStreamStatus は、クライアントのストリームを状態の参照のために返す。
func GetClientStreamStatus(ctx context.Context, deps AdminStreamDeps, clientID, streamID string) (*ssdomain.SsfStream, error) {
	return ownedStream(ctx, deps, clientID, streamID)
}

// ChangeClientStreamStatus は受信側の要求で状態を変える。受信側が求めた変更なので Stream Updated Event は送らない。
func ChangeClientStreamStatus(ctx context.Context, deps AdminStreamDeps, clientID, streamID string, status ssdomain.SsfStreamStatus, reason string, now time.Time) (*ssdomain.SsfStream, error) {
	if !status.Valid() {
		return nil, &InvalidStreamRequestError{Detail: "status must be enabled, paused, or disabled."}
	}
	if utf8.RuneCountInString(reason) > maxClientTextLength {
		return nil, &InvalidStreamRequestError{Detail: "reason is too long."}
	}
	stream, err := ownedStream(ctx, deps, clientID, streamID)
	if err != nil {
		return nil, err
	}
	result, err := deps.StreamRepo.ChangeStatus(ctx, stream.TenantID, stream.ID, ssdomain.StatusChange{
		Status: status, Actor: ssdomain.SsfStreamStatusActorReceiver, Reason: reason, At: now,
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, ErrStreamNotFound
	}
	if !result.Applied {
		// 管理者が止めた状態と同じ disabled の要求は、何も変えないので拒まない。
		if status == ssdomain.SsfStreamStatusDisabled {
			return ownedStream(ctx, deps, clientID, streamID)
		}
		return nil, ErrStreamHeld
	}
	stream.Status, stream.StatusChangedBy, stream.StatusReason = status, ssdomain.SsfStreamStatusActorReceiver, reason
	if result.Previous == status {
		return stream, nil
	}
	return stream, emit(deps.Emit, statusChangedEvent(stream.TenantID, stream.ID, status, now))
}

// VerifyClientStream は、state をそのまま返す検証イベントの配送を一つ作る。
func VerifyClientStream(ctx context.Context, deps AdminStreamDeps, clientID, streamID string, state *string, now time.Time) error {
	if state != nil && utf8.RuneCountInString(*state) > maxClientTextLength {
		return &InvalidStreamRequestError{Detail: "state is too long."}
	}
	stream, err := ownedStream(ctx, deps, clientID, streamID)
	if err != nil {
		return err
	}
	if !stream.KeepsDeliveries() {
		return &InvalidStreamRequestError{Detail: "the stream is disabled."}
	}
	reserved, err := deps.StreamRepo.ReserveVerification(ctx, stream.TenantID, stream.ID, now, ssdomain.VerificationInterval)
	if err != nil {
		return err
	}
	if !reserved {
		retryAfter := ssdomain.VerificationInterval
		if stream.LastVerificationAt != nil {
			retryAfter = min(retryAfter, max(time.Second, stream.LastVerificationAt.Add(ssdomain.VerificationInterval).Sub(now)))
		}
		return &VerificationRateLimitedError{RetryAfter: retryAfter}
	}
	return enqueue(ctx, deps.DeliveryRepo, stream, now, func(d *ssdomain.SecurityEventDelivery) {
		d.Verification = &ssdomain.VerificationEvent{State: state}
	})
}
