package core

import (
	"context"
	"fmt"
)

type ClusterConfig struct {
	Provenance         Provenance `json:"provenance" jsonschema:"API source and MCP collection time of this result"`
	Content            string     `json:"content" jsonschema:"bounded OpenSVC cluster configuration file content returned by the daemon"`
	SizeBytes          int        `json:"size_bytes" jsonschema:"complete redacted configuration file size in bytes before MCP output truncation"`
	ReturnedBytes      int        `json:"returned_bytes" jsonschema:"number of configuration content bytes included in this result"`
	Truncated          bool       `json:"truncated" jsonschema:"whether configuration content was omitted after the 65536-byte output limit"`
	RedactionRequested bool       `json:"redaction_requested" jsonschema:"whether the MCP required daemon-side secret redaction for this request; always true"`
	URLsRedacted       int        `json:"urls_redacted,omitempty" jsonschema:"the number of URLs given without the credentials the daemon keeps: the url of a store, and of the DEFAULT section a store#<name> section inherits, as get_object_status gives it, without its user information, query and fragment, or as … when not an absolute path nor a <scheme>:// URL; and the user information of every other URL, a proxy or a comment included; absent when none"`
}

func (s *Service) GetClusterConfig(ctx context.Context) (ClusterConfig, error) {
	file, err := s.readConfigFile(ctx, "/api/cluster/config/file", "")
	if err != nil {
		return ClusterConfig{}, fmt.Errorf("get cluster config: %w", err)
	}
	return ClusterConfig{
		Provenance: s.newProvenance(), Content: file.content, SizeBytes: file.sizeBytes,
		ReturnedBytes: len(file.content), Truncated: file.truncated, RedactionRequested: true, URLsRedacted: file.urlsRedacted,
	}, nil
}
