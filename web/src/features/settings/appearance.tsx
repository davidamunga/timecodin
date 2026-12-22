import { useSelector } from '@tanstack/react-store'
import { Segmented } from '../../components/ui/segmented'
import { Setting } from '../../components/ui/setting'
import { setTheme, ui } from '../../lib/store'

export function Appearance() {
  const theme = useSelector(ui, (s) => s.theme)
  return (
    <Setting title="Theme" about="Light, dark, or follow the system. Saved on this device.">
      <Segmented
        label="Theme"
        value={theme}
        onChange={setTheme}
        options={[
          { value: 'system', label: 'Auto' },
          { value: 'light', label: 'Light' },
          { value: 'dark', label: 'Dark' },
        ]}
      />
    </Setting>
  )
}
