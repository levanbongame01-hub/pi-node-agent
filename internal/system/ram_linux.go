//go:build linux

package system

import("bufio";"fmt";"os";"strconv";"strings")

// ReadRAMUsagePercent reports physical-memory use from Linux /proc, not cgroups.
func ReadRAMUsagePercent()(float64,error){
 b,err:=os.ReadFile("/proc/meminfo");if err!=nil{return 0,fmt.Errorf("read /proc/meminfo: %w",err)}
 return parseMemInfo(string(b))
}
func parseMemInfo(content string)(float64,error){
 var total,available uint64
 s:=bufio.NewScanner(strings.NewReader(content))
 for s.Scan(){f:=strings.Fields(s.Text());if len(f)<2{continue};v,e:=strconv.ParseUint(f[1],10,64);if e!=nil{continue};switch strings.TrimSuffix(f[0],":"){case "MemTotal":total=v;case "MemAvailable":available=v}}
 if err:=s.Err();err!=nil{return 0,fmt.Errorf("parse /proc/meminfo: %w",err)}
 if total==0||available>total{return 0,fmt.Errorf("invalid memory values in /proc/meminfo")}
 return float64(total-available)*100/float64(total),nil
}
