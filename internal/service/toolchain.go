package service

import (
	"strings"

	"github.com/spf13/viper"
)

const (
	defaultLibreOfficeBin = "soffice"
	defaultPandocBin      = "pandoc"
	defaultPDFToPPMBin    = "pdftoppm"
	defaultPDFToHTMLBin   = "pdftohtml"
	defaultGhostscriptBin = "gs"
)

type ToolBinaries struct {
	LibreOffice string
	Pandoc      string
	PDFToPPM    string
	PDFToHTML   string
	Ghostscript string
}

func NewToolBinaries(cfg *viper.Viper) ToolBinaries {
	return ToolBinaries{
		LibreOffice: resolveToolBinary(cfg.GetString("libreoffice.bin"), defaultLibreOfficeBin),
		Pandoc:      resolveToolBinary(cfg.GetString("pandoc.bin"), defaultPandocBin),
		PDFToPPM:    resolveToolBinary(cfg.GetString("pdftools.pdftoppm_bin"), defaultPDFToPPMBin),
		PDFToHTML:   resolveToolBinary(cfg.GetString("pdftools.pdftohtml_bin"), defaultPDFToHTMLBin),
		Ghostscript: resolveToolBinary(cfg.GetString("pdftools.ghostscript_bin"), defaultGhostscriptBin),
	}
}

func resolveToolBinary(configured, fallback string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return fallback
}
