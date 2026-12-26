//go:build !windows

package winservice

import "github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"

func GrantWorkspaceACLs(workspace.Layout) error { return ErrUnsupportedPlatform }

func GrantShimReadExecuteACL(string) error { return ErrUnsupportedPlatform }

func GrantAgentACLs(workspace.Layout, string, string) error { return ErrUnsupportedPlatform }

func GrantFolderChange(string, string) error { return ErrUnsupportedPlatform }
