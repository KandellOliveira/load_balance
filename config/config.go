package config

import (
	"io/ioutil"

	"gopkg.in/yaml.v2"
)

type ServerCfg struct {
	URL    string `yaml:"url"`
	Weight int    `yaml:"weight"`
}

type StickyCfg struct {
	Type     string `yaml:"type"`
	Cookie   string `yaml:"cookie_name"`
	JWTClaim string `yaml:"jwt_claim"`
}

type Config struct {
	Strategy string      `yaml:"strategy"`
	Sticky   StickyCfg   `yaml:"sticky"`
	Servers  []ServerCfg `yaml:"servers"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var c Config

	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, err
	}

	return &c, nil
}
