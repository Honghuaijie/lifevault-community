package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/biz"
	httpErrors "lifevault-service/internal/errors"
)

const maxEventNoteBytes = 200 * 1024

var eventDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type EventService struct {
	v1.UnimplementedEventServer

	uc *biz.EventUsecase
}

func NewEventService(uc *biz.EventUsecase) *EventService {
	return &EventService{uc: uc}
}

func (s *EventService) CreateEvent(ctx context.Context, req *v1.CreateEventRequest) (*v1.CreateEventReply, error) {
	input, err := validateCreateEventRequest(req)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.CreateEvent(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.CreateEventReply{Code: 0, Message: successMessage("CreateEvent"), Data: data}, nil
}

func (s *EventService) GetEvent(ctx context.Context, req *v1.GetEventRequest) (*v1.GetEventReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.GetEventReply{Code: 0, Message: successMessage("GetEvent"), Data: data}, nil
}

func (s *EventService) ListEvents(ctx context.Context, req *v1.ListEventsRequest) (*v1.ListEventsReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	planID, err := validateEventID(req.GetPlanId())
	if err != nil {
		return nil, err
	}
	ctx, err = withListPage(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.ListEvents(ctx, planID)
	if err != nil {
		return nil, err
	}
	return &v1.ListEventsReply{Code: 0, Message: successMessage("ListEvents"), Data: data}, nil
}

func (s *EventService) UpdateEvent(ctx context.Context, req *v1.UpdateEventRequest) (*v1.UpdateEventReply, error) {
	input, err := validateUpdateEventRequest(req)
	if err != nil {
		return nil, err
	}
	data, err := s.uc.UpdateEvent(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.UpdateEventReply{Code: 0, Message: successMessage("UpdateEvent"), Data: data}, nil
}

func (s *EventService) MoveEvent(ctx context.Context, req *v1.MoveEventRequest) (*v1.MoveEventReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	targetPlanID, err := validateEventID(req.GetTargetPlanId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.MoveEvent(ctx, id, targetPlanID)
	if err != nil {
		return nil, err
	}
	return &v1.MoveEventReply{Code: 0, Message: successMessage("MoveEvent"), Data: data}, nil
}

func (s *EventService) DeleteEvent(ctx context.Context, req *v1.DeleteEventRequest) (*v1.DeleteEventReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.DeleteEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.DeleteEventReply{Code: 0, Message: successMessage("DeleteEvent"), Data: data}, nil
}

func (s *EventService) ListDeletedEvents(ctx context.Context, req *v1.ListDeletedEventsRequest) (*v1.ListDeletedEventsReply, error) {
	if req == nil {
		req = &v1.ListDeletedEventsRequest{}
	}
	ctx, err := withListPage(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.ListDeletedEvents(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ListDeletedEventsReply{Code: 0, Message: successMessage("ListDeletedEvents"), Data: data}, nil
}

func (s *EventService) RestoreEvent(ctx context.Context, req *v1.RestoreEventRequest) (*v1.RestoreEventReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.RestoreEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.RestoreEventReply{Code: 0, Message: successMessage("RestoreEvent"), Data: data}, nil
}

func (s *EventService) PermanentlyDeleteEvent(ctx context.Context, req *v1.PermanentlyDeleteEventRequest) (*v1.PermanentlyDeleteEventReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	data, err := s.uc.PermanentlyDeleteEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	return &v1.PermanentlyDeleteEventReply{Code: 0, Message: successMessage("PermanentlyDeleteEvent"), Data: data}, nil
}

func validateCreateEventRequest(req *v1.CreateEventRequest) (*biz.Event, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	planID, err := validateEventID(req.GetPlanId())
	if err != nil {
		return nil, err
	}
	name, eventDate, location, noteJSON, err := validateEventPayload(req.GetName(), req.GetEventDate(), req.GetLocation(), req.GetNoteJson())
	if err != nil {
		return nil, err
	}
	return &biz.Event{
		PlanID:    planID,
		Name:      name,
		EventDate: eventDate,
		Location:  location,
		NoteJSON:  noteJSON,
	}, nil
}

func validateUpdateEventRequest(req *v1.UpdateEventRequest) (*biz.Event, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	name, eventDate, location, noteJSON, err := validateEventPayload(req.GetName(), req.GetEventDate(), req.GetLocation(), req.GetNoteJson())
	if err != nil {
		return nil, err
	}
	return &biz.Event{
		ID:        id,
		Name:      name,
		EventDate: eventDate,
		Location:  location,
		NoteJSON:  noteJSON,
	}, nil
}

func validateEventID(id int32) (int32, error) {
	if id <= 0 {
		return 0, httpErrors.E(httpErrors.ErrInvalidID)
	}
	return id, nil
}

func validateEventPayload(name string, eventDate string, location string, noteJSON string) (string, time.Time, string, string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return "", time.Time{}, "", "", httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "name 不能为空")
	}
	if len([]rune(trimmedName)) > 100 {
		return "", time.Time{}, "", "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "name 长度不能超过 100")
	}

	trimmedLocation := strings.TrimSpace(location)
	if len([]rune(trimmedLocation)) > 200 {
		return "", time.Time{}, "", "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "location 长度不能超过 200")
	}

	parsedDate, err := parseEventDate(eventDate)
	if err != nil {
		return "", time.Time{}, "", "", err
	}

	normalizedNoteJSON, err := validateEventNoteJSON(noteJSON)
	if err != nil {
		return "", time.Time{}, "", "", err
	}
	return trimmedName, parsedDate, trimmedLocation, normalizedNoteJSON, nil
}

func parseEventDate(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, httpErrors.EWithMessage(httpErrors.ErrMissingRequiredField, "event_date 不能为空")
	}
	if value != strings.TrimSpace(value) {
		return time.Time{}, httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "event_date 必须是 YYYY-MM-DD")
	}
	if !eventDatePattern.MatchString(value) {
		return time.Time{}, httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "event_date 必须是 YYYY-MM-DD")
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, time.UTC)
	if err != nil || parsed.Format("2006-01-02") != value {
		return time.Time{}, httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "event_date 必须是 YYYY-MM-DD")
	}
	return parsed, nil
}

func validateEventNoteJSON(value string) (string, error) {
	if len([]byte(value)) > maxEventNoteBytes {
		return "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json 不能超过 200KiB")
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}

	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return "", httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json 不是合法的 JSON")
	}
	if err := validateEventNoteNode(doc, true); err != nil {
		return "", err
	}
	return trimmed, nil
}

func validateEventNoteNode(node map[string]interface{}, isRoot bool) error {
	typeValue, ok := node["type"].(string)
	if !ok || strings.TrimSpace(typeValue) == "" {
		if isRoot {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json 根节点必须包含非空 type")
		}
		return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json 节点必须包含非空 type")
	}
	if isRoot && typeValue != "doc" {
		return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json 根节点 type 必须是 doc")
	}

	if attrs, exists := node["attrs"]; exists {
		if _, ok := attrs.(map[string]interface{}); !ok {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json attrs 必须是 object")
		}
	}

	if marks, exists := node["marks"]; exists {
		markList, ok := marks.([]interface{})
		if !ok {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json marks 必须是 array")
		}
		for _, mark := range markList {
			markNode, ok := mark.(map[string]interface{})
			if !ok {
				return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json mark 必须是 object")
			}
			markType, ok := markNode["type"].(string)
			if !ok || strings.TrimSpace(markType) == "" {
				return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json mark 必须包含非空 type")
			}
			if attrs, exists := markNode["attrs"]; exists {
				if _, ok := attrs.(map[string]interface{}); !ok {
					return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json mark attrs 必须是 object")
				}
			}
		}
	}

	content, hasContent := node["content"]
	if hasContent {
		children, ok := content.([]interface{})
		if !ok {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json content 必须是 array")
		}
		for _, child := range children {
			childNode, ok := child.(map[string]interface{})
			if !ok {
				return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json content 节点必须是 object")
			}
			if err := validateEventNoteNode(childNode, false); err != nil {
				return err
			}
		}
	}

	if typeValue == "text" {
		if _, ok := node["text"].(string); !ok {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json text 节点必须包含 string 类型 text")
		}
		if hasContent {
			return httpErrors.EWithMessage(httpErrors.ErrInvalidParam, "note_json text 节点不能包含 content")
		}
	}
	return nil
}

func (s *EventService) SetEventCover(ctx context.Context, req *v1.SetEventCoverRequest) (*v1.SetEventCoverReply, error) {
	if req == nil {
		return nil, httpErrors.E(httpErrors.ErrInvalidRequestBody)
	}
	id, err := validateEventID(req.GetId())
	if err != nil {
		return nil, err
	}
	if req.GetMediaId() < 0 {
		return nil, httpErrors.E(httpErrors.ErrInvalidID)
	}
	data, err := s.uc.SetEventCover(ctx, id, req.GetMediaId())
	if err != nil {
		return nil, err
	}
	return &v1.SetEventCoverReply{Code: 0, Message: successMessage("SetEventCover"), Data: data}, nil
}
