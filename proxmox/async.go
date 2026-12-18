package proxmox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ReadData performs one authenticated GET and decodes the data field. The caller
// supplies an API-relative path and is responsible for escaping its components.
func (c *Client) ReadData(ctx context.Context, endpoint string, out any) error {
	return c.requestData(ctx, http.MethodGet, endpoint, nil, out)
}

// SubmitTask returns the original task identifier without waiting for completion.
// A missing response does not imply the operation failed. Reconcile before retrying.
// Configure the HTTP client to reject redirects for single-submission workflows.
func (c *Client) SubmitTask(ctx context.Context, endpoint string, params map[string]any) (string, error) {
	var id string
	if err := c.requestData(ctx, http.MethodPost, endpoint, ParamsToBody(params), &id); err != nil {
		return "", err
	}
	if !strings.HasPrefix(id, "UPID:") {
		return "", errors.New("missing Proxmox task identifier")
	}
	return id, nil
}

func (c *Client) requestData(ctx context.Context, method, endpoint string, body []byte, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !strings.HasPrefix(endpoint, "/") || strings.HasPrefix(endpoint, "//") {
		return errors.New("expected an API-relative path")
	}
	req, err := c.session.NewRequest(method, c.session.ApiUrl+endpoint, nil, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		// Do not allow the transport to rewind a submitted mutation.
		req.GetBody = nil
	}
	resp, err := c.session.Do(req.WithContext(ctx))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if resp != nil {
			return fmt.Errorf("Proxmox returned HTTP %d", resp.StatusCode)
		}
		return errors.New("Proxmox request failed without a usable response")
	}
	defer resp.Body.Close()
	var result struct {
		Data   json.RawMessage `json:"data"`
		Errors json.RawMessage `json:"errors"`
	}
	decoder := json.NewDecoder(resp.Body)
	if err := decoder.Decode(&result); err != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid Proxmox response")
	}
	if (len(result.Errors) > 0 && string(result.Errors) != "null") || len(result.Data) == 0 || string(result.Data) == "null" {
		return errors.New("missing or unsuccessful Proxmox response")
	}
	if err := json.Unmarshal(result.Data, out); err != nil {
		return errors.New("unexpected Proxmox data")
	}
	return nil
}

// CreationParameters validates the configuration and returns the form for one
// POST to the VM creation endpoint. Unlike Create, this performs no API calls,
// disk preallocation, resizing, HA updates or automatic rollback.
func (config ConfigQemu) CreationParameters(version Version) (map[string]any, error) {
	if config.VmID <= 0 {
		return nil, errors.New("an explicit VM ID is required")
	}
	if err := config.Validate(nil, version); err != nil {
		return nil, err
	}
	return config.createParams(version)
}

func (config ConfigQemu) createParams(version Version) (map[string]any, error) {
	_, params, err := config.mapToAPI(ConfigQemu{}, version)
	if err != nil {
		return nil, err
	}
	if config.Pool != nil && *config.Pool != "" {
		params["pool"] = *config.Pool
	}
	return params, nil
}

// ObserveTasks installs an optional callback before synchronous polling begins.
// Set it once, before sharing a client. The callback must be concurrency-safe.
// SubmitTask returns its identifier directly and does not invoke this callback.
func (c *Client) ObserveTasks(fn func(string)) {
	c.observeTask = fn
}
