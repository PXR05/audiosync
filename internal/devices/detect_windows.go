//go:build windows

package devices

import (
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ioctlStorageQueryProperty = 0x002D1400
	busTypeUSB                = 7
	busTypeSD                 = 12
	busTypeMMC                = 13
)

type storagePropertyQuery struct {
	PropertyID           uint32
	QueryType            uint32
	AdditionalParameters [1]byte
}

type storageDeviceDescriptor struct {
	Version               uint32
	Size                  uint32
	DeviceType            byte
	DeviceTypeModifier    byte
	RemovableMedia        byte
	CommandQueueing       byte
	VendorIDOffset        uint32
	ProductIDOffset       uint32
	ProductRevisionOffset uint32
	SerialNumberOffset    uint32
	BusType               uint32
	RawPropertiesLength   uint32
}

func DetectVolumes() ([]DetectedVolume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	sysDrive := strings.ToUpper(os.Getenv("SystemDrive"))
	if sysDrive == "" {
		sysDrive = "C:"
	}

	var out []DetectedVolume
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := fmt.Sprintf("%c:", 'A'+i)
		if strings.EqualFold(letter, sysDrive) {
			continue
		}
		rootPath := letter + `\`
		rootUTF16, err := windows.UTF16PtrFromString(rootPath)
		if err != nil {
			continue
		}
		driveType := windows.GetDriveType(rootUTF16)
		if driveType != windows.DRIVE_REMOVABLE && driveType != windows.DRIVE_FIXED {
			continue
		}

		busName := ""
		isRemovable := driveType == windows.DRIVE_REMOVABLE
		if bus, ok := queryBusType(letter); ok {
			switch bus {
			case busTypeUSB:
				busName = "USB"
			case busTypeSD:
				busName = "SD"
			case busTypeMMC:
				busName = "MMC"
			default:
				busName = "FIXED"
			}
			if driveType == windows.DRIVE_FIXED && bus != busTypeUSB && bus != busTypeSD && bus != busTypeMMC {
				continue
			}
		} else if driveType == windows.DRIVE_FIXED {
			continue
		} else {
			busName = "REMOVABLE"
		}

		volLabelBuf := make([]uint16, windows.MAX_PATH+1)
		var serial uint32
		var maxCompLen, fsFlags uint32
		err = windows.GetVolumeInformation(
			rootUTF16,
			&volLabelBuf[0],
			uint32(len(volLabelBuf)),
			&serial,
			&maxCompLen,
			&fsFlags,
			nil,
			0,
		)
		if err != nil {
			continue
		}

		var freeBytesAvail, totalBytes, totalFree uint64
		if err := windows.GetDiskFreeSpaceEx(rootUTF16, &freeBytesAvail, &totalBytes, &totalFree); err != nil {
			continue
		}

		label := windows.UTF16ToString(volLabelBuf)
		serialStr := fmt.Sprintf("%04X-%04X", serial>>16, serial&0xFFFF)
		markerID := ""
		if m, ok := ReadDeviceMarker(rootPath); ok {
			markerID = m.MarkerID
		}

		out = append(out, DetectedVolume{
			MountPath:    rootPath,
			VolumeLabel:  label,
			VolumeSerial: serialStr,
			MarkerID:     markerID,
			BusType:      busName,
			TotalBytes:   totalBytes,
			FreeBytes:    freeBytesAvail,
			Removable:    isRemovable,
		})
	}
	return out, nil
}

func queryBusType(driveLetter string) (uint32, bool) {
	devPath, err := windows.UTF16PtrFromString(`\\.\` + driveLetter)
	if err != nil {
		return 0, false
	}
	h, err := windows.CreateFile(
		devPath,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)

	var query storagePropertyQuery
	var outBuf [1024]byte
	var bytesReturned uint32
	err = windows.DeviceIoControl(
		h,
		ioctlStorageQueryProperty,
		(*byte)(unsafe.Pointer(&query)),
		uint32(unsafe.Sizeof(query)),
		&outBuf[0],
		uint32(len(outBuf)),
		&bytesReturned,
		nil,
	)
	if err != nil || bytesReturned < uint32(unsafe.Sizeof(storageDeviceDescriptor{})) {
		return 0, false
	}
	desc := (*storageDeviceDescriptor)(unsafe.Pointer(&outBuf[0]))
	return desc.BusType, true
}

func hideFile(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return err
	}
	return windows.SetFileAttributes(p, attrs|windows.FILE_ATTRIBUTE_HIDDEN)
}
