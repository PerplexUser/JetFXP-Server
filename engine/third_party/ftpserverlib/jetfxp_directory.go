package ftpserver

import (
	"fmt"
	"io"
	"os"
	"path"
)

type DirectoryStream interface {
	Readdir(int) ([]os.FileInfo, error)
	Close() error
}
type StreamingDirectoryDriver interface {
	OpenDirectory(string) (DirectoryStream, error)
}

func (c *clientHandler) streamDirectory(param, command string) (bool, error) {
	driver, ok := c.driver.(StreamingDirectoryDriver)
	if !ok {
		return false, nil
	}
	if !c.server.settings.DisableLISTArgs && command != "STAT" {
		param = c.checkLISTArgs(param)
	}
	name := c.absPath(param)
	c.SetListPath(name)
	st, err := c.driver.Stat(name)
	if err == nil && !st.IsDir() {
		return false, nil
	}
	var dir DirectoryStream
	if err == nil {
		dir, err = driver.OpenDirectory(name)
	}
	if err != nil {
		c.writeMessage(StatusFileActionNotTaken, fmt.Sprintf("Could not list: %v", err))
		return true, nil
	}
	defer dir.Close()
	if command == "STAT" {
		defer c.multilineAnswer(StatusDirectoryStatus, "STAT "+param)()
		for {
			rows, err := dir.Readdir(128)
			for _, row := range rows {
				c.writeLine(" " + c.fileStat(row))
			}
			if err == io.EOF {
				return true, nil
			}
			if err != nil {
				return true, err
			}
		}
	}
	tr, err := c.TransferOpen(command + " " + param)
	if err != nil {
		return true, nil
	}
	for {
		rows, readErr := dir.Readdir(128)
		for _, row := range rows {
			switch command {
			case "LIST":
				_, err = fmt.Fprintf(tr, "%s\r\n", c.fileStat(row))
			case "NLST":
				_, err = fmt.Fprintf(tr, "%s\r\n", path.Join(c.getRelativePath(name), row.Name()))
			case "MLSD":
				err = c.writeMLSxEntry(tr, row)
			}
			if err != nil {
				break
			}
		}
		if err != nil || readErr != nil {
			if err == nil && readErr != io.EOF {
				err = readErr
			}
			c.TransferClose(tr, err)
			return true, nil
		}
	}
}
