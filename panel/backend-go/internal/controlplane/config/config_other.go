//go:build !windows

package config

func defaultDataDirForOS() string {
	return defaultDataDir
}

func defaultFrontendDistDirForOS(string) string {
	return defaultFrontendDistDir
}

func defaultPublicAssetsDirForOS(string) string {
	return defaultPublicAssetsDir
}
