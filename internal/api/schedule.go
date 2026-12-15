package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/AxelBroberg/kpivia/internal/api/gen"
	"github.com/AxelBroberg/kpivia/internal/delivery"
	"github.com/AxelBroberg/kpivia/internal/schedule"
)

var errNoSchedule = clientError(http.StatusServiceUnavailable, "Scheduling needs the metadata database and encryption keys.")

func (s *Server) schedule() (*schedule.Service, error) {
	if s.deps.Schedule == nil {
		return nil, errNoSchedule
	}
	return s.deps.Schedule, nil
}

func scheduleError(err error) error {
	switch {
	case errors.Is(err, schedule.ErrNotFound):
		return errNotFound
	case errors.Is(err, schedule.ErrConflict):
		return clientError(http.StatusConflict, err.Error())
	case errors.Is(err, schedule.ErrInvalid):
		return clientError(http.StatusUnprocessableEntity, err.Error())
	}
	return err
}

func toAPISubscription(s schedule.Subscription) gen.Subscription {
	rs := make([]gen.SubscriptionRecipient, len(s.Recipients))
	for i, r := range s.Recipients {
		id, label := r.ID, r.Label
		rs[i] = gen.SubscriptionRecipient{Id: &id, Kind: gen.SubscriptionRecipientKind(r.Kind), UserId: r.UserID, ChannelId: r.ChannelID, Label: &label}
		if r.Email != "" {
			e := gen.Email(r.Email)
			rs[i].Email = &e
		}
	}
	return gen.Subscription{
		Id: s.ID, OwnerId: s.OwnerID, Name: s.Name, TargetKind: gen.SubscriptionTargetKind(s.TargetKind), TargetId: s.TargetID,
		Cron: s.Cron, Timezone: s.Timezone, Format: gen.SubscriptionFormat(s.Format), Message: s.Message,
		SendAsOwner: s.SendAsOwner, Enabled: s.Enabled, NextRunAt: s.NextRunAt, LastRunAt: s.LastRunAt,
		Recipients: rs, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func fromAPISubscription(in gen.SubscriptionInput) schedule.Input {
	rs := make([]schedule.RecipientInput, len(in.Recipients))
	for i, r := range in.Recipients {
		rs[i] = schedule.RecipientInput{Kind: schedule.RecipientKind(r.Kind), UserID: r.UserId, ChannelID: r.ChannelId}
		if r.Email != nil {
			rs[i].Email = string(*r.Email)
		}
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return schedule.Input{
		Name: in.Name, TargetID: in.TargetId, Cron: in.Cron, Timezone: in.Timezone, Format: string(in.Format),
		Message: deref(in.Message), SendAsOwner: deref(in.SendAsOwner), Enabled: enabled, Recipients: rs,
	}
}

func toAPIChannel(c schedule.Channel) gen.DeliveryChannel {
	return gen.DeliveryChannel{Id: c.ID, Name: c.Name, Kind: gen.DeliveryChannelKind(c.Kind), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func fromAPIChannel(in gen.DeliveryChannelInput) schedule.ChannelInput {
	return schedule.ChannelInput{Name: in.Name, Kind: delivery.Kind(in.Kind), URL: deref(in.Url), Secret: deref(in.Secret)}
}

// GetScheduleSettings implements gen.StrictServerInterface.
func (s *Server) GetScheduleSettings(context.Context, gen.GetScheduleSettingsRequestObject) (gen.GetScheduleSettingsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	st := svc.Settings()
	return gen.GetScheduleSettings200JSONResponse{EmailEnabled: st.EmailEnabled, SendAsOwnerAllowed: st.SendAsOwnerAllowed, MaxRecipients: st.MaxRecipients}, nil
}

// ListSubscriptions implements gen.StrictServerInterface.
func (s *Server) ListSubscriptions(ctx context.Context, req gen.ListSubscriptionsRequestObject) (gen.ListSubscriptionsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	subs, err := svc.List(ctx, deref(req.Params.All))
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.Subscription, len(subs))
	for i, x := range subs {
		items[i] = toAPISubscription(x)
	}
	return gen.ListSubscriptions200JSONResponse{Items: items}, nil
}

// CreateSubscription implements gen.StrictServerInterface.
func (s *Server) CreateSubscription(ctx context.Context, req gen.CreateSubscriptionRequestObject) (gen.CreateSubscriptionResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	out, err := svc.Create(ctx, fromAPISubscription(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.CreateSubscription201JSONResponse(toAPISubscription(out)), nil
}

// GetSubscription implements gen.StrictServerInterface.
func (s *Server) GetSubscription(ctx context.Context, req gen.GetSubscriptionRequestObject) (gen.GetSubscriptionResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	out, err := svc.Get(ctx, req.SubscriptionId)
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.GetSubscription200JSONResponse(toAPISubscription(out)), nil
}

// UpdateSubscription implements gen.StrictServerInterface.
func (s *Server) UpdateSubscription(ctx context.Context, req gen.UpdateSubscriptionRequestObject) (gen.UpdateSubscriptionResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	out, err := svc.Update(ctx, req.SubscriptionId, fromAPISubscription(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.UpdateSubscription200JSONResponse(toAPISubscription(out)), nil
}

// DeleteSubscription implements gen.StrictServerInterface.
func (s *Server) DeleteSubscription(ctx context.Context, req gen.DeleteSubscriptionRequestObject) (gen.DeleteSubscriptionResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.Delete(ctx, req.SubscriptionId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.DeleteSubscription204Response{}, nil
}

// RunSubscription implements gen.StrictServerInterface.
func (s *Server) RunSubscription(ctx context.Context, req gen.RunSubscriptionRequestObject) (gen.RunSubscriptionResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	id, err := svc.RunNow(ctx, req.SubscriptionId)
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.RunSubscription202JSONResponse{RunId: id}, nil
}

// ListSubscriptionRuns implements gen.StrictServerInterface.
func (s *Server) ListSubscriptionRuns(ctx context.Context, req gen.ListSubscriptionRunsRequestObject) (gen.ListSubscriptionRunsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	runs, err := svc.Runs(ctx, req.SubscriptionId, 20)
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.SubscriptionRun, len(runs))
	for i, r := range runs {
		ds := make([]gen.RecipientOutcome, len(r.Deliveries))
		for j, d := range r.Deliveries {
			ds[j] = gen.RecipientOutcome{RecipientId: d.RecipientID, Status: gen.RecipientOutcomeStatus(d.Status), Reason: d.Reason}
		}
		items[i] = gen.SubscriptionRun{Id: r.ID, ScheduledFor: r.ScheduledFor, Trigger: gen.SubscriptionRunTrigger(r.Trigger),
			Status: gen.SubscriptionRunStatus(r.Status), StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, Deliveries: ds}
	}
	return gen.ListSubscriptionRuns200JSONResponse{Items: items}, nil
}

// ListDeliveryChannels implements gen.StrictServerInterface.
func (s *Server) ListDeliveryChannels(ctx context.Context, _ gen.ListDeliveryChannelsRequestObject) (gen.ListDeliveryChannelsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	cs, err := svc.Channels(ctx)
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.DeliveryChannel, len(cs))
	for i, c := range cs {
		items[i] = toAPIChannel(c)
	}
	return gen.ListDeliveryChannels200JSONResponse{Items: items}, nil
}

// CreateDeliveryChannel implements gen.StrictServerInterface.
func (s *Server) CreateDeliveryChannel(ctx context.Context, req gen.CreateDeliveryChannelRequestObject) (gen.CreateDeliveryChannelResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	c, err := svc.CreateChannel(ctx, fromAPIChannel(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.CreateDeliveryChannel201JSONResponse(toAPIChannel(c)), nil
}

// UpdateDeliveryChannel implements gen.StrictServerInterface.
func (s *Server) UpdateDeliveryChannel(ctx context.Context, req gen.UpdateDeliveryChannelRequestObject) (gen.UpdateDeliveryChannelResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	c, err := svc.UpdateChannel(ctx, req.ChannelId, fromAPIChannel(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.UpdateDeliveryChannel200JSONResponse(toAPIChannel(c)), nil
}

// DeleteDeliveryChannel implements gen.StrictServerInterface.
func (s *Server) DeleteDeliveryChannel(ctx context.Context, req gen.DeleteDeliveryChannelRequestObject) (gen.DeleteDeliveryChannelResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteChannel(ctx, req.ChannelId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.DeleteDeliveryChannel204Response{}, nil
}
