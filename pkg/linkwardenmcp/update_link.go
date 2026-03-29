package linkwardenmcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/irfansofyana/linkwarden-mcp-server/pkg/linkwarden"
	"github.com/irfansofyana/linkwarden-mcp-server/pkg/mcpgo"
	"github.com/irfansofyana/linkwarden-mcp-server/pkg/observability"
)

// UpdateLink returns a tool for updating a link (including moving between collections)
func UpdateLink(
	obs *observability.Observability,
	client *linkwarden.ClientWithResponses,
) mcpgo.Tool {
	params := []mcpgo.ToolParameter{
		mcpgo.WithNumber(
			"id",
			mcpgo.Description("The ID of the link to update."),
			mcpgo.Required(),
		),
		mcpgo.WithString(
			"name",
			mcpgo.Description("The new name of the link."),
		),
		mcpgo.WithString(
			"url",
			mcpgo.Description("The new URL of the link."),
		),
		mcpgo.WithString(
			"description",
			mcpgo.Description("The new description of the link."),
		),
		mcpgo.WithNumber(
			"collectionId",
			mcpgo.Description("The ID of the collection to move the link to."),
		),
		mcpgo.WithString(
			"color",
			mcpgo.Description("The color of the link."),
		),
		mcpgo.WithString(
			"icon",
			mcpgo.Description("The icon of the link."),
		),
		mcpgo.WithString(
			"iconWeight",
			mcpgo.Description("The icon weight of the link."),
		),
		mcpgo.WithArray(
			"tags",
			mcpgo.Description("List of tags for the link. Each tag should have 'id' and/or 'name' fields. If not provided, existing tags are preserved."),
		),
	}

	handler := func(ctx context.Context, req mcpgo.CallToolRequest) (*mcpgo.ToolResult, error) {
		client, err := getClientFromContextOrDefault(ctx, client)
		if err != nil {
			return mcpgo.NewToolResultError(err.Error()), nil
		}

		args := make(map[string]interface{})

		validator := NewValidator(&req)
		validator.ValidateAndAddRequiredInt(args, "id")
		validator.ValidateAndAddOptionalString(args, "name")
		validator.ValidateAndAddOptionalString(args, "url")
		validator.ValidateAndAddOptionalString(args, "description")
		validator.ValidateAndAddOptionalInt(args, "collectionId")
		validator.ValidateAndAddOptionalString(args, "color")
		validator.ValidateAndAddOptionalString(args, "icon")
		validator.ValidateAndAddOptionalString(args, "iconWeight")
		validator.ValidateAndAddOptionalArray(args, "tags")

		if result, err := validator.HandleErrorsIfAny(); result != nil {
			return result, err
		}

		id := int(args["id"].(int64))

		// Step 1: Fetch current link data (API requires full object on update)
		getResp, err := client.GetLinkWithResponse(ctx, id)
		if err != nil {
			return mcpgo.NewToolResultError("Failed to fetch link: " + err.Error()), nil
		}
		if getResp.JSON200 == nil {
			return mcpgo.NewToolResultError("Failed to fetch link: " + getResp.Status()), nil
		}

		// Parse current link into a map so we can build the update body
		currentData, err := json.Marshal(getResp.JSON200)
		if err != nil {
			return mcpgo.NewToolResultError("Failed to parse current link data: " + err.Error()), nil
		}

		var currentLink map[string]interface{}
		if err := json.Unmarshal(currentData, &currentLink); err != nil {
			return mcpgo.NewToolResultError("Failed to parse current link data: " + err.Error()), nil
		}

		// Extract the response object (API wraps it in "response")
		if resp, ok := currentLink["response"]; ok {
			if respMap, ok := resp.(map[string]interface{}); ok {
				currentLink = respMap
			}
		}

		// Step 2: Build update body starting from current data
		body := &linkwarden.UpdateLinkJSONRequestBody{}
		body.Id = &id

		// Name: use new value or keep current
		if name, ok := args["name"].(string); ok {
			body.Name = &name
		} else if name, ok := currentLink["name"].(string); ok {
			body.Name = &name
		}

		// URL: use new value or keep current
		if url, ok := args["url"].(string); ok {
			body.Url = &url
		} else if url, ok := currentLink["url"].(string); ok {
			body.Url = &url
		}

		// Description: use new value or keep current
		if description, ok := args["description"].(string); ok {
			body.Description = &description
		} else if description, ok := currentLink["description"].(string); ok {
			body.Description = &description
		}

		// Color
		if color, ok := args["color"].(string); ok {
			body.Color = &color
		} else if color, ok := currentLink["color"].(string); ok {
			body.Color = &color
		}

		// Icon
		if icon, ok := args["icon"].(string); ok {
			body.Icon = &icon
		} else if icon, ok := currentLink["icon"].(string); ok {
			body.Icon = &icon
		}

		// IconWeight
		if iconWeight, ok := args["iconWeight"].(string); ok {
			body.IconWeight = &iconWeight
		} else if iconWeight, ok := currentLink["iconWeight"].(string); ok {
			body.IconWeight = &iconWeight
		}

		// Collection: use new collectionId or keep current
		ownerId := 0
		if coll, ok := currentLink["collection"].(map[string]interface{}); ok {
			if oid, ok := coll["ownerId"].(float64); ok {
				ownerId = int(oid)
			}
		}
		if ownerId == 0 {
			if cid, ok := currentLink["createdById"].(float64); ok {
				ownerId = int(cid)
			}
		}

		targetCollectionId := 0
		if collectionId, ok := args["collectionId"].(int64); ok {
			cid := int(collectionId)
			targetCollectionId = cid
			body.Collection = &struct {
				Id      *int `json:"id,omitempty"`
				OwnerId *int `json:"ownerId,omitempty"`
			}{
				Id:      &cid,
				OwnerId: &ownerId,
			}
		} else if coll, ok := currentLink["collection"].(map[string]interface{}); ok {
			if collId, ok := coll["id"].(float64); ok {
				cid := int(collId)
				targetCollectionId = cid
				body.Collection = &struct {
					Id      *int `json:"id,omitempty"`
					OwnerId *int `json:"ownerId,omitempty"`
				}{
					Id:      &cid,
					OwnerId: &ownerId,
				}
			}
		}

		// Tags: use new tags or keep current
		if tags, ok := args["tags"].([]interface{}); ok {
			tagStructs := make([]struct {
				Id   *int    `json:"id,omitempty"`
				Name *string `json:"name,omitempty"`
			}, len(tags))
			for i, tag := range tags {
				if tagMap, ok := tag.(map[string]interface{}); ok {
					if idVal, ok := tagMap["id"].(int64); ok {
						tid := int(idVal)
						tagStructs[i].Id = &tid
					} else if idVal, ok := tagMap["id"].(float64); ok {
						tid := int(idVal)
						tagStructs[i].Id = &tid
					}
					if nameVal, ok := tagMap["name"].(string); ok {
						tagStructs[i].Name = &nameVal
					}
				}
			}
			body.Tags = &tagStructs
		} else if currentTags, ok := currentLink["tags"].([]interface{}); ok {
			tagStructs := make([]struct {
				Id   *int    `json:"id,omitempty"`
				Name *string `json:"name,omitempty"`
			}, len(currentTags))
			for i, tag := range currentTags {
				if tagMap, ok := tag.(map[string]interface{}); ok {
					if idVal, ok := tagMap["id"].(float64); ok {
						tid := int(idVal)
						tagStructs[i].Id = &tid
					}
					if nameVal, ok := tagMap["name"].(string); ok {
						tagStructs[i].Name = &nameVal
					}
				}
			}
			body.Tags = &tagStructs
		} else {
			emptyTags := make([]struct {
				Id   *int    `json:"id,omitempty"`
				Name *string `json:"name,omitempty"`
			}, 0)
			body.Tags = &emptyTags
		}

		// Step 3: Send update
		resp, err := client.UpdateLinkWithResponse(ctx, id, *body)
		if err != nil {
			return mcpgo.NewToolResultError("Failed to update link: " + err.Error()), nil
		}

		if resp.JSON200 != nil {
			// Return compact response instead of full object to save context window
			linkName := ""
			if body.Name != nil {
				linkName = *body.Name
			}
			summary := fmt.Sprintf(
				"OK: Link %d (%s) updated successfully. collectionId=%d",
				id, linkName, targetCollectionId,
			)
			return mcpgo.NewToolResultText(summary), nil
		}

		return mcpgo.NewToolResultError("Failed to update link: " + resp.Status()), nil
	}

	return mcpgo.NewTool(
		"update_link",
		"Updates a link by its ID. Can change name, URL, description, tags, and move the link to a different collection by specifying collectionId. Automatically preserves existing fields that are not specified.",
		params,
		handler,
	)
}
