package dfutil

import (
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// Framer is an interface that allows any type to be treated as a data frame
type Framer interface {
	Frames() data.Frames
}

// FrameResponse creates a backend.DataResponse that contains the Framer's data.Frames
func FrameResponse(f Framer) backend.DataResponse {
	return backend.DataResponse{
		Frames: f.Frames(),
	}
}

// FrameResponseWithError creates a backend.DataResponse with the error's contents (if not nil), and the Framer's data.Frames
// This function is particularly useful if you have a function that returns `(Framer, error)`, which is a very common pattern
func FrameResponseWithError(f Framer, err error) backend.DataResponse {
	if err != nil {
		if backend.IsDownstreamHTTPError(err) {
			err = backend.DownstreamError(err)
		}
		res := backend.ErrorResponseWithErrorSource(err)
		backend.Logger.Debug("Error response", "errorsource", res.ErrorSource, "error", res.Error)
		return res
	}

	return FrameResponse(f)
}

// PartialFrameResponse is like FrameResponseWithError but keeps any rows gathered before
// the error. The error is still reported, so alerting never treats partial data as complete.
func PartialFrameResponse(f Framer, err error) backend.DataResponse {
	res := FrameResponseWithError(f, err)
	if err != nil {
		if frames := f.Frames(); len(frames) > 0 && frames[0].Rows() > 0 {
			res.Frames = frames
		}
	}
	return res
}
