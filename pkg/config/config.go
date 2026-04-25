package config

import (
	"os"
	"time"

	"github.com/spf13/viper"
)

func ApplyDefaults(conf *viper.Viper) *viper.Viper {
	conf.SetDefault("http.host", "0.0.0.0")
	conf.SetDefault("http.port", 8200)
	conf.SetDefault("http.public_url", "")

	conf.SetDefault("runtime.mode", "local")
	conf.SetDefault("runtime.docker.bin", "docker")
	conf.SetDefault("runtime.docker.image", "goconv-tools:latest")
	conf.SetDefault("runtime.docker.extra_args", []string{})

	conf.SetDefault("libreoffice.max_concurrency", 4)
	conf.SetDefault("libreoffice.queue_mode", "wait")
	conf.SetDefault("libreoffice.queue_timeout", 30*time.Second)
	conf.SetDefault("libreoffice.exec_timeout", 120*time.Second)

	conf.SetDefault("pandoc.exec_timeout", 60*time.Second)

	conf.SetDefault("pdftools.default_image_dpi", 150)

	conf.SetDefault("limits.max_file_size", int64(100*1024*1024))

	conf.SetDefault("features.enable_markdown", true)
	conf.SetDefault("features.enable_pdf_raster", true)
	conf.SetDefault("features.enable_pdf_manipulate", true)
	conf.SetDefault("features.enable_thumbnail", true)

	conf.SetDefault("log.level", "info")

	return conf
}

func DefaultConfig() *viper.Viper {
	return ApplyDefaults(viper.New())
}

func NewConfig(p string) *viper.Viper {
	envConf := os.Getenv("APP_CONF")
	if envConf == "" {
		envConf = p
	}
	return getConfig(envConf)
}

func getConfig(path string) *viper.Viper {
	conf := ApplyDefaults(viper.New())
	conf.SetConfigFile(path)
	err := conf.ReadInConfig()
	if err != nil {
		panic(err)
	}
	expandEnvValues(conf)
	return conf
}

func expandEnvValues(conf *viper.Viper) {
	for _, key := range conf.AllKeys() {
		value, ok := conf.Get(key).(string)
		if !ok {
			continue
		}
		expanded := os.ExpandEnv(value)
		if expanded != value {
			conf.Set(key, expanded)
		}
	}
}
