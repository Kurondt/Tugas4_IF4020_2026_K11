package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// WalkTransactions reads and validates the history envelope without buffering its ciphertext records.
func (c *Client) WalkTransactions(ctx context.Context, userID string, visit func(Transaction)) *Problem {
	return c.withResponse(ctx, http.MethodGet, "/transactions/"+url.PathEscape(userID), nil, false, func(body io.Reader) error {
		return decodeHistory(ctx, body, userID, visit)
	})
}

func decodeHistory(ctx context.Context, body io.Reader, userID string, visit func(Transaction)) error {
	decoder := json.NewDecoder(body)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return errors.New("history must be a JSON object")
	}
	var id string
	var sawTransactions bool
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		switch key {
		case "user_id":
			if err := decoder.Decode(&id); err != nil {
				return err
			}
			if id != userID {
				return errors.New("history account does not match the request")
			}
		case "transactions":
			if sawTransactions {
				return errors.New("duplicate history array")
			}
			sawTransactions = true
			if err := decodeTransactions(ctx, decoder, visit); err != nil {
				return err
			}
		default:
			if err := decoder.Decode(new(json.RawMessage)); err != nil {
				return err
			}
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return errors.New("invalid end of history")
	}
	if id == "" || !sawTransactions || decoder.Decode(new(any)) != io.EOF {
		return errors.New("incomplete or invalid history")
	}
	return nil
}

func decodeTransactions(ctx context.Context, decoder *json.Decoder, visit func(Transaction)) error {
	start, err := decoder.Token()
	if err != nil {
		return err
	}
	if start == nil {
		return nil
	}
	if start != json.Delim('[') {
		return errors.New("transactions must be an array")
	}
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var record Transaction
		if err := decoder.Decode(&record); err != nil {
			return err
		}
		visit(record)
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
		return errors.New("invalid end of transactions")
	}
	return nil
}
