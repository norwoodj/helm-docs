package helm

import (
	"os"
	"path/filepath"

	"github.com/norwoodj/helm-docs/pkg/util"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func FindChartDirectories(chartSearchRoot string) ([]string, error) {
	ignoreFilename := viper.GetString("ignore-file")
	ignoreContext := util.NewIgnoreContext(ignoreFilename)
	chartDirs := make([]string, 0)

	ignoreRoot, err := filepath.Abs(chartSearchRoot)
	if err != nil {
		return nil, err
	}
	walkRoot, err := filepath.EvalSymlinks(ignoreRoot)
	if err != nil {
		return nil, err
	}
	ignoreRoot = ignoreContext.MatchRoot(ignoreRoot, walkRoot)

	err = filepath.Walk(walkRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relativePath, err := filepath.Rel(walkRoot, path)
		if err != nil {
			return err
		}
		ignorePath := filepath.Join(ignoreRoot, relativePath)

		if info.IsDir() && ignoreContext.ShouldIgnore(ignorePath, info) {
			log.Debugf("Ignoring directory %s", path)
			return filepath.SkipDir
		}

		if filepath.Base(path) == "Chart.yaml" {
			if ignoreContext.ShouldIgnore(ignorePath, info) {
				log.Debugf("Ignoring chart file %s", path)
				return nil
			}
			chartDirs = append(chartDirs, filepath.Dir(relativePath))
		}

		return nil
	})

	return chartDirs, err
}
