package cmd

import (
	"github.com/spf13/cobra"
	"github.com/xruins/zipcepter/pkg/extractor"
	"go.uber.org/zap"
	"log"
	"runtime"

	"os"
)

const (
	behaviourOnConversionFailureExtractOriginal = "keep"
	BehaviourOnConversionFailureAbort
	BehaviourOnConversionFailureDiscard
)

var RootCmd = &cobra.Command{
	Use:   "zipcepter",
	Short: "Extract a ZIP file with conversion by external command",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return applyFileConfig(cmd)
	},
	Run: func(cmd *cobra.Command, args []string) {
		l, err := zap.NewProduction()
		if err != nil {
			log.Fatal(err)
		}
		defer l.Sync()
		behaviourOnConversionFailure, ok := extractor.BehaviourOnConversionFailureMap[onFailure]
		if !ok {
			log.Fatalf("unexpected on-failure value. available: keep, abort, discard")
		}

		behaviourForConflict, ok := extractor.BehaviourForConflictMap[conflict]
		if !ok {
			log.Fatalf("unexpected conflict value. available: keep, abort, discard")
		}

		e, err := extractor.NewZIPExtractor(
			destination,
			concurrency,
			deleteSourceFileWhenSuccess,
			behaviourOnConversionFailure,
			behaviourForConflict,
			encoding,
			l,
			extensionAndCommandMap,
			convertRules,
			excludeExtensions,
		)
		if err != nil {
			log.Fatalf("failed to create extractor: %v", err)
		}
		ctx := cmd.Context()
		l.Info("starting extractor", zap.Strings("args", os.Args))
		for _, f := range args {
			l.Info("started to extract a ZIP file", zap.String("file", f))
			err := e.Extract(ctx, f)
			if err != nil {
				log.Fatalf("Extract Error: %v", err)
			}
		}
	},
}

var destination, onFailure, conflict, encoding string
var extensionAndCommandMap map[string]string
var convertRules []extractor.ConvertRule
var excludeExtensions []string
var deleteSourceFileWhenSuccess bool
var concurrency int64

func init() {
	RootCmd.PersistentFlags().StringVarP(&destination, "destination", "d", "", "Destination extract ZIP files to")
	RootCmd.PersistentFlags().VarP(newMapFlag(&extensionAndCommandMap), "map", "m",
		`Extensions to convert and command for matched files, formatted as ext[,ext...]:ext=command.
May be repeated or joined with commas (e.g. -m 'jpg,png:jxl=cjxl - -,wav:flac=flac -c -8 -').
Takes precedence over convert_rules in ~/.config/zipcepter.yaml (or .yml)`)
	RootCmd.PersistentFlags().StringSliceVarP(&excludeExtensions, "exclude-extensions", "x", nil, "Extensions to exclude from extraction (comma-separated, without leading dot)")
	RootCmd.PersistentFlags().BoolVarP(&deleteSourceFileWhenSuccess, "delete-on-success", "s", false, "Delete source file when success")
	RootCmd.PersistentFlags().Int64VarP(&concurrency, "concurrency", "c", int64(runtime.GOMAXPROCS(0)), "Concurrency limit for conversion commands")
	RootCmd.PersistentFlags().StringVarP(&encoding, "encoding", "e", "",
		`Encoding of filenames inside the ZIP archive (e.g. Shift_JIS, EUC-JP, GBK).
If not specified, encoding is auto-detected for entries without the UTF-8 flag.`)
	RootCmd.PersistentFlags().StringVarP(&onFailure, "on-failure", "f", "keep",
		`Specify behaviour when conversion command failed (keep, abort, discard).
keep: extract an original file
abort: abort extraction entirely
discard: extract nothing`)
	RootCmd.PersistentFlags().StringVarP(&conflict, "conflict", "o", "ignore",
		`Specify behaviour when destination file already exists (ignore, overwrite, abort).
ignore: keep existing file
overwrite: overwrite existing file
abort: abort extraction entirely`)
}
