package koanf

import "github.com/knadh/koanf/v2"

func New(delim string) *koanf.Koanf {
	return koanf.NewWithConf(koanf.Conf{
		Delim:       delim,
		StrictMerge: true,
	})
}
