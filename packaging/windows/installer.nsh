!macro customInstall
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command "$d = ''$INSTDIR''; $p = [Environment]::GetEnvironmentVariable(''Path'', ''User''); $parts = @(); if ($p) { $parts = $p -split '';'' | Where-Object { $_ -and $_ -ne $d } }; $parts += $d; [Environment]::SetEnvironmentVariable(''Path'', ($parts -join '';''), ''User'')"'
  Pop $0
!macroend

!macro customUnInstall
  nsExec::Exec 'powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command "$d = ''$INSTDIR''; $p = [Environment]::GetEnvironmentVariable(''Path'', ''User''); if ($p) { $parts = $p -split '';'' | Where-Object { $_ -and $_ -ne $d }; [Environment]::SetEnvironmentVariable(''Path'', ($parts -join '';''), ''User'') }"'
  Pop $0
!macroend
