package utils

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/ark"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/newsunlab86/yunshe/account"
	arkmodel "github.com/volcengine/volcengine-go-sdk/service/arkruntime/model"
)

type CreateChatModelOption func(o *option)

func NewChatModel(ctx context.Context, llm *account.Provider, opts ...CreateChatModelOption) (cm model.ToolCallingChatModel, err error) {
	o := &option{}
	for _, opt := range opts {
		opt(o)
	}

	conf := &ark.ChatModelConfig{
		APIKey:      llm.Parameters["api_key"].(string),
		BaseURL:     llm.Url,
		Region:      "cn-beijing",
		Model:       llm.Parameters["model_name"].(string),
		MaxTokens:   o.MaxTokens,
		Temperature: o.Temperature,
		TopP:        o.TopP,
	}
	if o.DisableThinking != nil && *o.DisableThinking {
		conf.Thinking = &arkmodel.Thinking{
			Type: arkmodel.ThinkingTypeDisabled,
		}
	}
	if o.JsonSchema != nil {
		conf.ResponseFormat = &ark.ResponseFormat{
			Type: arkmodel.ResponseFormatJSONSchema,
			JSONSchema: &arkmodel.ResponseFormatJSONSchemaJSONSchemaParam{
				Name:        o.JsonSchema.Name,
				Description: o.JsonSchema.Description,
				Schema:      o.JsonSchema.JSONSchema,
				Strict:      o.JsonSchema.Strict,
			},
		}
	}
	cm, err = ark.NewChatModel(ctx, conf)

	if err != nil {
		return nil, err
	}
	if cm == nil {
		return nil, fmt.Errorf("no model config")
	}

	return cm, nil
}

type option struct {
	MaxTokens       *int
	Temperature     *float32
	TopP            *float32
	DisableThinking *bool
	JsonSchema      *openai.ChatCompletionResponseFormatJSONSchema
}

func WithMaxTokens(maxTokens int) CreateChatModelOption {
	return func(o *option) {
		o.MaxTokens = &maxTokens
	}
}

func WithTemperature(temp float32) CreateChatModelOption {
	return func(o *option) {
		o.Temperature = &temp
	}
}

func WithTopP(topP float32) CreateChatModelOption {
	topP = 0.9
	return func(o *option) {
		o.TopP = &topP
	}
}

func WithDisableThinking(disable bool) CreateChatModelOption {
	return func(o *option) {
		o.DisableThinking = &disable
	}
}

func WithResponseFormatJsonSchema(schema *openai.ChatCompletionResponseFormatJSONSchema) CreateChatModelOption {
	return func(o *option) {
		o.JsonSchema = schema
	}
}
