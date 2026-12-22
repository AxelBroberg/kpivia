// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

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
		Cron: s.Cron, Rule: toAPIRule(s.Rule), Timezone: s.Timezone, Format: gen.SubscriptionFormat(s.Format), Message: s.Message,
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
		Name: in.Name, TargetKind: string(deref(in.TargetKind)), TargetID: in.TargetId, Cron: deref(in.Cron), Rule: fromAPIRule(in.Rule), Timezone: in.Timezone, Format: string(in.Format),
		Message: deref(in.Message), SendAsOwner: deref(in.SendAsOwner), Enabled: enabled, Recipients: rs,
	}
}

// The API and stored rules have the same JSON form.
func toAPIRule(r *schedule.Rule) *gen.ScheduleRule {
	return convertRule[gen.ScheduleRule](r)
}

func fromAPIRule(r *gen.ScheduleRule) *schedule.Rule {
	return convertRule[schedule.Rule](r)
}

func convertRule[T, S any](in *S) *T {
	if in == nil {
		return nil
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil
	}
	out := new(T)
	if json.Unmarshal(b, out) != nil {
		return nil
	}
	return out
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

func toAPIAlert(a schedule.Alert) (gen.Alert, error) {
	var cond gen.AlertCondition
	if err := json.Unmarshal(a.Condition, &cond); err != nil {
		return gen.Alert{}, fmt.Errorf("stored alert condition: %w", err)
	}
	rs := make([]gen.SubscriptionRecipient, len(a.Recipients))
	for i, r := range a.Recipients {
		id, label := r.ID, r.Label
		rs[i] = gen.SubscriptionRecipient{Id: &id, Kind: gen.SubscriptionRecipientKind(r.Kind), UserId: r.UserID, ChannelId: r.ChannelID, Label: &label}
		if r.Email != "" {
			e := gen.Email(r.Email)
			rs[i].Email = &e
		}
	}
	return gen.Alert{
		Id: a.ID, OwnerId: a.OwnerID, Name: a.Name, TargetKind: gen.AlertTargetKind(a.TargetKind), TargetId: a.TargetID, TargetBlock: nonEmpty(a.TargetBlock),
		Condition: cond, Cron: a.Cron, Rule: toAPIRule(a.Rule), Timezone: a.Timezone, RepeatMinutes: a.RepeatMinutes,
		NotifyOnRecovery: a.NotifyOnRecovery, SendAsOwner: a.SendAsOwner, Enabled: a.Enabled,
		SnoozedUntil: a.SnoozedUntil, NextRunAt: a.NextRunAt, LastRunAt: a.LastRunAt, State: gen.AlertState(a.State),
		Recipients: rs, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}, nil
}

func fromAPIAlert(in gen.AlertInput) (schedule.AlertInput, error) {
	cond, err := json.Marshal(in.Condition)
	if err != nil {
		return schedule.AlertInput{}, err
	}
	sub := fromAPISubscription(gen.SubscriptionInput{Recipients: in.Recipients})
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	recovery := true
	if in.NotifyOnRecovery != nil {
		recovery = *in.NotifyOnRecovery
	}
	return schedule.AlertInput{
		Name: in.Name, TargetKind: string(deref(in.TargetKind)), TargetID: in.TargetId, TargetBlock: deref(in.TargetBlock), Condition: cond, Cron: deref(in.Cron), Rule: fromAPIRule(in.Rule), Timezone: in.Timezone,
		RepeatMinutes: deref(in.RepeatMinutes), NotifyOnRecovery: recovery, SendAsOwner: deref(in.SendAsOwner),
		Enabled: enabled, Recipients: sub.Recipients,
	}, nil
}

// ListAlerts implements gen.StrictServerInterface.
func (s *Server) ListAlerts(ctx context.Context, req gen.ListAlertsRequestObject) (gen.ListAlertsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	as, err := svc.ListAlerts(ctx, deref(req.Params.All))
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.Alert, len(as))
	for i, a := range as {
		if items[i], err = toAPIAlert(a); err != nil {
			return nil, err
		}
	}
	return gen.ListAlerts200JSONResponse{Items: items}, nil
}

// CreateAlert implements gen.StrictServerInterface.
func (s *Server) CreateAlert(ctx context.Context, req gen.CreateAlertRequestObject) (gen.CreateAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	in, err := fromAPIAlert(*req.Body)
	if err != nil {
		return nil, err
	}
	a, err := svc.CreateAlert(ctx, in)
	if err != nil {
		return nil, scheduleError(err)
	}
	out, err := toAPIAlert(a)
	return gen.CreateAlert201JSONResponse(out), err
}

// GetAlert implements gen.StrictServerInterface.
func (s *Server) GetAlert(ctx context.Context, req gen.GetAlertRequestObject) (gen.GetAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	a, err := svc.GetAlert(ctx, req.AlertId)
	if err != nil {
		return nil, scheduleError(err)
	}
	out, err := toAPIAlert(a)
	return gen.GetAlert200JSONResponse(out), err
}

// UpdateAlert implements gen.StrictServerInterface.
func (s *Server) UpdateAlert(ctx context.Context, req gen.UpdateAlertRequestObject) (gen.UpdateAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	in, err := fromAPIAlert(*req.Body)
	if err != nil {
		return nil, err
	}
	a, err := svc.UpdateAlert(ctx, req.AlertId, in)
	if err != nil {
		return nil, scheduleError(err)
	}
	out, err := toAPIAlert(a)
	return gen.UpdateAlert200JSONResponse(out), err
}

// DeleteAlert implements gen.StrictServerInterface.
func (s *Server) DeleteAlert(ctx context.Context, req gen.DeleteAlertRequestObject) (gen.DeleteAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteAlert(ctx, req.AlertId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.DeleteAlert204Response{}, nil
}

// SnoozeAlert implements gen.StrictServerInterface.
func (s *Server) SnoozeAlert(ctx context.Context, req gen.SnoozeAlertRequestObject) (gen.SnoozeAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	a, err := svc.Snooze(ctx, req.AlertId, req.Body.Until)
	if err != nil {
		return nil, scheduleError(err)
	}
	out, err := toAPIAlert(a)
	return gen.SnoozeAlert200JSONResponse(out), err
}

// EvaluateAlert implements gen.StrictServerInterface.
func (s *Server) EvaluateAlert(ctx context.Context, req gen.EvaluateAlertRequestObject) (gen.EvaluateAlertResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.EvaluateNow(ctx, req.AlertId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.EvaluateAlert202Response{}, nil
}

// ListAlertHistory implements gen.StrictServerInterface.
func (s *Server) ListAlertHistory(ctx context.Context, req gen.ListAlertHistoryRequestObject) (gen.ListAlertHistoryResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	evs, err := svc.AlertHistory(ctx, req.AlertId)
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.AlertEvent, len(evs))
	for i, e := range evs {
		items[i] = gen.AlertEvent{Id: e.ID, Recipient: e.Recipient, Own: e.Own, From: e.From, To: e.To, Notice: gen.AlertEventNotice(e.Notice), At: e.At}
	}
	return gen.ListAlertHistory200JSONResponse{Items: items}, nil
}

func toAPIRefresh(j schedule.RefreshJob) gen.RefreshJob {
	warm := j.WarmUserIDs
	if warm == nil {
		warm = []uuid.UUID{}
	}
	return gen.RefreshJob{
		Id: j.ID, OwnerId: j.OwnerID, Name: j.Name, Kind: gen.RefreshJobKind(j.Kind), TargetId: j.TargetID, Cron: j.Cron,
		Timezone: j.Timezone, Enabled: j.Enabled, WarmUserIds: warm, CacheTtlMinutes: j.CacheTTLMinutes,
		DestSourceId: j.DestSourceID, DestTable: j.DestTable, RetentionDays: j.RetentionDays, NextRunAt: j.NextRunAt,
		LastRunAt: j.LastRunAt, LastStatus: gen.RefreshJobLastStatus(j.LastStatus), LastDetail: j.LastDetail, LastRows: j.LastRows,
		CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt,
	}
}

func fromAPIRefresh(in gen.RefreshJobInput) schedule.RefreshInput {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var warm []uuid.UUID
	if in.WarmUserIds != nil {
		warm = *in.WarmUserIds
	}
	return schedule.RefreshInput{
		Name: in.Name, Kind: string(in.Kind), TargetID: in.TargetId, Cron: in.Cron, Timezone: in.Timezone, Enabled: enabled,
		WarmUserIDs: warm, CacheTTLMinutes: deref(in.CacheTtlMinutes), DestSourceID: in.DestSourceId,
		DestTable: deref(in.DestTable), RetentionDays: deref(in.RetentionDays),
	}
}

// ListRefreshJobs implements gen.StrictServerInterface.
func (s *Server) ListRefreshJobs(ctx context.Context, _ gen.ListRefreshJobsRequestObject) (gen.ListRefreshJobsResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	js, err := svc.ListRefresh(ctx)
	if err != nil {
		return nil, scheduleError(err)
	}
	items := make([]gen.RefreshJob, len(js))
	for i, j := range js {
		items[i] = toAPIRefresh(j)
	}
	return gen.ListRefreshJobs200JSONResponse{Items: items}, nil
}

// CreateRefreshJob implements gen.StrictServerInterface.
func (s *Server) CreateRefreshJob(ctx context.Context, req gen.CreateRefreshJobRequestObject) (gen.CreateRefreshJobResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	j, err := svc.CreateRefresh(ctx, fromAPIRefresh(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.CreateRefreshJob201JSONResponse(toAPIRefresh(j)), nil
}

// GetRefreshJob implements gen.StrictServerInterface.
func (s *Server) GetRefreshJob(ctx context.Context, req gen.GetRefreshJobRequestObject) (gen.GetRefreshJobResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	j, err := svc.GetRefresh(ctx, req.JobId)
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.GetRefreshJob200JSONResponse(toAPIRefresh(j)), nil
}

// UpdateRefreshJob implements gen.StrictServerInterface.
func (s *Server) UpdateRefreshJob(ctx context.Context, req gen.UpdateRefreshJobRequestObject) (gen.UpdateRefreshJobResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	j, err := svc.UpdateRefresh(ctx, req.JobId, fromAPIRefresh(*req.Body))
	if err != nil {
		return nil, scheduleError(err)
	}
	return gen.UpdateRefreshJob200JSONResponse(toAPIRefresh(j)), nil
}

// DeleteRefreshJob implements gen.StrictServerInterface.
func (s *Server) DeleteRefreshJob(ctx context.Context, req gen.DeleteRefreshJobRequestObject) (gen.DeleteRefreshJobResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.DeleteRefresh(ctx, req.JobId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.DeleteRefreshJob204Response{}, nil
}

// RunRefreshJob implements gen.StrictServerInterface.
func (s *Server) RunRefreshJob(ctx context.Context, req gen.RunRefreshJobRequestObject) (gen.RunRefreshJobResponseObject, error) {
	svc, err := s.schedule()
	if err != nil {
		return nil, err
	}
	if err := svc.RefreshNow(ctx, req.JobId); err != nil {
		return nil, scheduleError(err)
	}
	return gen.RunRefreshJob202Response{}, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
