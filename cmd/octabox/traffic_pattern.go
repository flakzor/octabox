package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	tp "github.com/enfein/mieru/v3/apis/trafficpattern"
	pb "github.com/enfein/mieru/v3/pkg/appctl/appctlpb"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func decodeMieruTrafficPattern(s string) error {
	if s == "" {
		return nil
	}
	p, err := tp.Decode(strings.ReplaceAll(s, " ", "+"))
	if err != nil {
		return err
	}
	if hasUnknownTrafficFields(p.ProtoReflect()) || (p.GetNonce() != nil && p.GetNonce().Type != nil && (p.GetNonce().GetType() < 0 || p.GetNonce().GetType() > 3)) {
		return fmt.Errorf("traffic pattern содержит неизвестные поля или значения версии Mieru; исходный base64 сохранён")
	}
	return tp.Validate(p)
}
func hasUnknownTrafficFields(m protoreflect.Message) bool {
	if len(m.GetUnknown()) != 0 {
		return true
	}
	unknown := false
	m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if f.Kind() == protoreflect.MessageKind && !f.IsList() && !f.IsMap() && hasUnknownTrafficFields(v.Message()) {
			unknown = true
			return false
		}
		return true
	})
	return unknown
}
func (a *App) trafficPattern(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Encoded string          `json:"encoded"`
		Pattern json.RawMessage `json:"pattern"`
		Action  string          `json:"action"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "некорректный запрос")
		return
	}
	switch req.Action {
	case "decode":
		if req.Encoded == "" {
			writeJSON(w, 200, map[string]interface{}{"pattern": map[string]interface{}{}})
			return
		}
		p, err := tp.Decode(strings.ReplaceAll(req.Encoded, " ", "+"))
		if err != nil {
			writeError(w, 400, "не удалось декодировать traffic pattern: "+err.Error())
			return
		}
		if hasUnknownTrafficFields(p.ProtoReflect()) || (p.GetNonce() != nil && p.GetNonce().Type != nil && (p.GetNonce().GetType() < 0 || p.GetNonce().GetType() > 3)) {
			writeError(w, 400, "Traffic pattern содержит неизвестные поля новой версии Mieru; визуальное редактирование недоступно, исходный base64 сохранён")
			return
		}
		if err = tp.Validate(p); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		data, err := protojson.Marshal(p)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]interface{}{"pattern": json.RawMessage(data)})
	case "encode":
		p := &pb.TrafficPattern{}
		if len(req.Pattern) == 0 {
			writeError(w, 400, "отсутствует pattern")
			return
		}
		if err := protojson.Unmarshal(req.Pattern, p); err != nil {
			writeError(w, 400, "некорректный traffic pattern: "+err.Error())
			return
		}
		if hasUnknownTrafficFields(p.ProtoReflect()) || (p.GetNonce() != nil && p.GetNonce().Type != nil && (p.GetNonce().GetType() < 0 || p.GetNonce().GetType() > 3)) {
			writeError(w, 400, "неизвестный параметр traffic pattern")
			return
		}
		if err := tp.Validate(p); err != nil {
			writeError(w, 400, fmt.Sprintf("некорректный traffic pattern: %v", err))
			return
		}
		writeJSON(w, 200, map[string]interface{}{"encoded": tp.Encode(p)})
	default:
		writeError(w, 400, "неизвестное действие")
	}
}
