package rest

import (
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/pasarguard/node/common"
)

func speedCapFailureStatus(err error) int {
	switch status.Code(err) {
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.InvalidArgument:
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (s *Service) SetUserSpeeds(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	request := &common.SetUserSpeedsRequest{}
	if err = proto.Unmarshal(body, request); err != nil {
		http.Error(w, "Failed to decode speed caps", http.StatusBadRequest)
		return
	}

	response, err := s.ApplyUserSpeeds(r.Context(), request)
	if err != nil {
		http.Error(w, status.Convert(err).Message(), speedCapFailureStatus(err))
		return
	}

	raw, err := proto.Marshal(response)
	if err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
	_, _ = w.Write(raw)
}
