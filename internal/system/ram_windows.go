//go:build windows

package system

import("fmt";"syscall";"unsafe")

type memoryStatusEx struct{length uint32;memoryLoad uint32;totalPhys uint64;availPhys uint64;totalPageFile uint64;availPageFile uint64;totalVirtual uint64;availVirtual uint64;availExtendedVirtual uint64}

// ReadRAMUsagePercent uses Windows GlobalMemoryStatusEx for physical RAM.
func ReadRAMUsagePercent()(float64,error){
 k:=syscall.NewLazyDLL("kernel32.dll");p:=k.NewProc("GlobalMemoryStatusEx")
 if err:=k.Load();err!=nil{return 0,fmt.Errorf("load kernel32: %w",err)}
 if err:=p.Find();err!=nil{return 0,fmt.Errorf("find GlobalMemoryStatusEx: %w",err)}
 s:=memoryStatusEx{length:uint32(unsafe.Sizeof(memoryStatusEx{}))}
 r,_,e:=p.Call(uintptr(unsafe.Pointer(&s)))
 if r==0{if e!=syscall.Errno(0){return 0,fmt.Errorf("GlobalMemoryStatusEx: %w",e)};return 0,fmt.Errorf("GlobalMemoryStatusEx failed")}
 return float64(s.memoryLoad),nil
}
