package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var ErrNotFound = errors.New("machine not found")

type Machine struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  string `json:"size"`
	OS    string `json:"os"`
	State string `json:"state"`
	IP    string `json:"ip,omitempty"`
}

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: http.DefaultClient,
	}
}

func (c *Client) Create(ctx context.Context, name, size, os string) (*Machine, error) {
	payload, err := json.Marshal(map[string]string{
		"name": name,
		"size": size,
		"os":   os,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.BaseURL+"/machines", bytes.NewReader(payload),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("cloud create failed: HTTP %d", resp.StatusCode)
	}

	var machine Machine
	if err := json.NewDecoder(resp.Body).Decode(&machine); err != nil {
		return nil, err
	}

	return &machine, nil
}

func (c *Client) Get(ctx context.Context, id string) (*Machine, error) {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, c.BaseURL+"/machines/"+id, nil,
	)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloud get failed: HTTP %d", resp.StatusCode)
	}

	var machine Machine
	if err := json.NewDecoder(resp.Body).Decode(&machine); err != nil {
		return nil, err
	}

	return &machine, nil
}

func (c *Client) Delete(ctx context.Context, id string) error {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodDelete, c.BaseURL+"/machines/"+id, nil,
	)
	if err != nil {
		return err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("cloud delete failed: HTTP %d", resp.StatusCode)
	}

	return nil
}
