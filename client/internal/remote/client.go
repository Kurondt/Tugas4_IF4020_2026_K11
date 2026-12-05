// Package remote implements the encrypted store's HTTP contract.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

func New(baseURL string, transport *http.Client) *Client {
	return &Client{baseURL: baseURL, http: transport}
}

func (c *Client) Catalog(ctx context.Context) (Catalog, *Problem) {
	var result Catalog
	problem := c.call(ctx, http.MethodGet, "/catalog", nil, &result, false)
	if problem == nil && (result.Products == nil || result.Discounts == nil) {
		problem = &Problem{Kind: BadGateway, Message: "The store returned an incomplete catalog."}
	}
	return result, problem
}

func (c *Client) Activate(ctx context.Context, input ActivateRequest) (Balance, *Problem) {
	var result Balance
	problem := c.call(ctx, http.MethodPost, "/activate", input, &result, true)
	return result, problem
}

func (c *Client) Balance(ctx context.Context, userID string) (Balance, *Problem) {
	var result Balance
	problem := c.call(ctx, http.MethodGet, "/balance/"+url.PathEscape(userID), nil, &result, false)
	return result, problem
}

func (c *Client) Topup(ctx context.Context, input TopupRequest) (Balance, *Problem) {
	var result Balance
	problem := c.call(ctx, http.MethodPost, "/topup", input, &result, true)
	return result, problem
}

func (c *Client) Purchase(ctx context.Context, input PurchaseRequest) (PurchaseResult, *Problem) {
	var result PurchaseResult
	problem := c.call(ctx, http.MethodPost, "/transact", input, &result, true)
	return result, problem
}

func (c *Client) BatchQuote(ctx context.Context, input BatchQuoteRequest) (BatchQuoteResult, *Problem) {
	var result BatchQuoteResult
	problem := c.call(ctx, http.MethodPost, "/batch-quote", input, &result, false)
	return result, problem
}

func (c *Client) call(ctx context.Context, method, route string, input, output any, writesState bool) *Problem {
	return c.withResponse(ctx, method, route, input, writesState, func(body io.Reader) error {
		decoder := json.NewDecoder(body)
		if err := decoder.Decode(output); err != nil {
			return err
		}
		if decoder.Decode(new(any)) != io.EOF {
			return errors.New("unexpected data after store response")
		}
		return nil
	})
}

func (c *Client) withResponse(ctx context.Context, method, route string, input any, writesState bool, decode func(io.Reader) error) *Problem {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return &Problem{Kind: Internal, Message: "The client could not prepare the store request."}
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.baseURL+route, body)
	if err != nil {
		return &Problem{Kind: Internal, Message: "The store address is invalid."}
	}
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.http.Do(request)
	if err != nil {
		return unknownOutcome("The client did not receive a response from the store.", writesState)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
		if err := decode(response.Body); err != nil {
			return unknownOutcome("The store returned an unreadable response.", writesState)
		}
		return nil
	case http.StatusNotImplemented:
		return &Problem{Kind: Unavailable, Message: "This service is not available on the store server yet."}
	case http.StatusBadRequest:
		return &Problem{Kind: BadRequest, Message: "The store rejected the request."}
	case http.StatusNotFound:
		return &Problem{Kind: NotFound, Message: "The store could not find the account, product, or discount."}
	case http.StatusConflict:
		return &Problem{Kind: Conflict, Message: "The store reports a conflict. Check the account before trying again."}
	default:
		return unknownOutcome("The store returned an unexpected response.", writesState)
	}
}

func unknownOutcome(message string, writesState bool) *Problem {
	if writesState {
		message += " The store may have saved your request. Check its status before retrying."
	}
	return &Problem{Kind: BadGateway, Message: message, Uncertain: writesState}
}
