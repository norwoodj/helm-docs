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

	// filepath.Walk does not follow a symlink given as the root, so walk the resolved
	// root, but keep matching ignore rules against the path the caller gave us.
	walkRoot := chartSearchRoot
	if resolvedRoot, err := filepath.EvalSymlinks(chartSearchRoot); err == nil {
		walkRoot = resolvedRoot
	}

	err := filepath.Walk(walkRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		logicalPath := path
		if rel, relErr := filepath.Rel(walkRoot, path); relErr == nil {
			logicalPath = filepath.Join(chartSearchRoot, rel)
		}
		absolutePath, _ := filepath.Abs(logicalPath)

		if info.IsDir() && ignoreContext.ShouldIgnore(absolutePath, info) {
			log.Debugf("Ignoring directory %s", path)
			return filepath.SkipDir
		}

		if filepath.Base(path) == "Chart.yaml" {
			if ignoreContext.ShouldIgnore(absolutePath, info) {
				log.Debugf("Ignoring chart file %s", path)
				return nil
			}
			relativeChartDir, err := filepath.Rel(walkRoot, filepath.Dir(path))

			if err != nil {
				return err
			}

			chartDirs = append(chartDirs, relativeChartDir)
		}

		return nil
	})

	return chartDirs, err
}
