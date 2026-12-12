package bookmarks

import "app/support"

const (
	maxURLLength   = 2048
	maxTitleLength = 255
	maxTags        = 20
	maxTagLength   = 50
)

type storeRequest struct {
	URL   string
	Title *string
	Tags  []string
}

// validateStore: url required|string|url|max:2048, title nullable|string|max:255,
// tags nullable|array|max:20, tags.* required|string|max:50.
func validateStore(in map[string]any) (storeRequest, *support.ValidationError) {
	v := &support.ValidationError{}
	var req storeRequest
	if u := v.String("url", in["url"], true, support.IsURL, support.URLMessage, maxURLLength); u != nil {
		req.URL = *u
	}
	req.Title = v.String("title", in["title"], false, nil, "", maxTitleLength)
	req.Tags = v.StringList("tags", in["tags"], maxTags, maxTagLength)
	return req, v
}
