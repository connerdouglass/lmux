package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/connerdouglass/lmux/logging"
)

func Classify(
	classifier Model,
	rules map[string]Model,
	fallback Model,
) Model {
	return &classifyModel{
		classifier: classifier,
		rules:      rules,
		fallback:   fallback,
	}
}

type classifyModel struct {
	classifier  Model
	rules       map[string]Model
	fallback    Model
	startupOnce startupOnce
}

func (cm *classifyModel) Label() string {
	return "classify"
}

func (cm *classifyModel) routingChildModels() []Model {
	return cm.models()
}

func (cm *classifyModel) Startup(ctx context.Context) error {
	return cm.startupOnce.Startup(ctx, cm.models())
}

func (cm *classifyModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking classify model", "rules", len(cm.rules))

	chosen, err := cm.choose(req)
	if err != nil {
		return nil, err
	}

	res, err := chosen.Invoke(req)
	if err != nil {
		return nil, wrapFailedCandidate(chosen, err)
	}
	return res, nil
}

func (cm *classifyModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, cm.models())
}

func (cm *classifyModel) Loaded(ctx context.Context) (bool, error) {
	return loadedAny(ctx, cm.models())
}

func (cm *classifyModel) choose(req *http.Request) (Model, error) {
	logger := logging.FromContext(req.Context())

	label, err := cm.classify(req)
	if err != nil {
		logger.Warn("classifier failed", "error", err)
		return cm.fallbackOrError(req, err)
	}

	model, ok := cm.rules[label]
	if !ok {
		err = fmt.Errorf("classifier returned unknown label %q", label)
		logger.Warn("classifier returned unknown label", "label", label)
		return cm.fallbackOrError(req, err)
	}

	logger.Debug("classifier selected rule",
		"label", label,
		"model", model.Label(),
	)
	return model, nil
}

func (cm *classifyModel) classify(req *http.Request) (string, error) {
	messages, err := requestMessages(req)
	if err != nil {
		return "", err
	}

	prompt := append(
		[]ChatMessage{TextMessage("system", classifierPrompt(cm.rules))},
		messages...,
	)

	raw, err := ChatComplete(req.Context(), cm.classifier, prompt)
	if err != nil {
		return "", err
	}

	label, ok := matchClassifierLabel(raw, cm.rules)
	if !ok {
		return "", fmt.Errorf("classifier returned unmatched result %q", raw)
	}

	return label, nil
}

func (cm *classifyModel) fallbackOrError(req *http.Request, err error) (Model, error) {
	if cm.fallback != nil {
		logging.FromContext(req.Context()).Debug(
			"using classify fallback",
			"error", err,
		)
		return cm.fallback, nil
	}
	return nil, err
}

func (cm *classifyModel) models() []Model {
	models := make([]Model, 0, len(cm.rules)+2)
	if cm.classifier != nil {
		models = append(models, cm.classifier)
	}
	for _, model := range cm.rules {
		models = append(models, model)
	}
	if cm.fallback != nil {
		models = append(models, cm.fallback)
	}
	return models
}

func classifierPrompt(rules map[string]Model) string {
	labels := make([]string, 0, len(rules))
	for label := range rules {
		labels = append(labels, label)
	}
	sort.Strings(labels)

	var b strings.Builder
	b.WriteString("You are a classifier. Read the conversation and reply with exactly one of the following labels, and nothing else:\n")
	for _, label := range labels {
		b.WriteString("- ")
		b.WriteString(label)
		b.WriteString("\n")
	}
	return b.String()
}

func requestMessages(req *http.Request) ([]ChatMessage, error) {
	if req.GetBody == nil {
		return nil, fmt.Errorf("request body is not replayable")
	}

	body, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()

	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}

	var payload struct {
		Messages []ChatMessage `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decode JSON request: %w", err)
	}

	return payload.Messages, nil
}

func matchClassifierLabel(raw string, rules map[string]Model) (string, bool) {
	normalized := normalizeClassifierLabel(raw)
	if _, ok := rules[normalized]; ok {
		return normalized, true
	}

	var matched string
	for label := range rules {
		if normalizeClassifierLabel(label) == normalized {
			return label, true
		}
		if strings.Contains(normalized, normalizeClassifierLabel(label)) {
			if matched != "" {
				return "", false
			}
			matched = label
		}
	}

	if matched != "" {
		return matched, true
	}
	return "", false
}

func normalizeClassifierLabel(label string) string {
	label = strings.TrimSpace(label)
	label = strings.Trim(label, "\"'`")
	return strings.ToLower(strings.TrimSpace(label))
}
