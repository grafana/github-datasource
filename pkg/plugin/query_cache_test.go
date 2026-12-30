package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/stretchr/testify/require"
)

type countingDatasource struct {
	Datasource
	queried []string
}

func (d *countingDatasource) QueryData(_ context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	res := backend.NewQueryDataResponse()
	for _, q := range req.Queries {
		d.queried = append(d.queried, q.RefID)
		frame := data.NewFrame(q.RefID)
		response := backend.DataResponse{Frames: data.Frames{frame}}
		switch q.RefID {
		case "error":
			response.Error = errors.New("rate limited")
		case "warning":
			frame.AppendNotices(data.Notice{Text: "incomplete"})
		}
		res.Responses[q.RefID] = response
	}
	return res, nil
}

func TestQueryDataCachesOnlyCompleteResponses(t *testing.T) {
	source := &countingDatasource{}
	cached := WithCaching(source)
	req := &backend.QueryDataRequest{}
	for _, id := range []string{"ok", "error", "warning"} {
		req.Queries = append(req.Queries, backend.DataQuery{RefID: id, JSON: []byte(`{"refId":"` + id + `"}`)})
	}
	for range 2 {
		res, err := cached.QueryData(t.Context(), req)
		require.NoError(t, err)
		require.Len(t, res.Responses, 3)
	}
	require.Equal(t, []string{"ok", "error", "warning", "error", "warning"}, source.queried)
}
