import { useForm } from '@tanstack/react-form'
import { Button } from '@/components/base/buttons/button'
import { SelectField, TextField } from '../../components/ui/fields'
import { FOLDER_COLORS, type Folder, type FolderColor } from '../../lib/api'

export type FolderDraft = Pick<Folder, 'name' | 'color' | 'parent_id'>

/** parents is undefined until the folders are here. */
export function NewFolder({ parents, onCreate }: { parents?: Folder[]; onCreate: (f: FolderDraft) => void }) {
  const form = useForm({
    defaultValues: { name: '', color: 'vermilion' as FolderColor, parent: '' },
    onSubmit: ({ value, formApi }) => {
      onCreate({ name: value.name.trim(), color: value.color, parent_id: value.parent ? Number(value.parent) : null })
      formApi.reset()
    },
  })
  return (
    <form
      className="inline-form"
      onSubmit={(e) => {
        e.preventDefault()
        form.handleSubmit()
      }}
    >
      <form.Field
        name="name"
        validators={{
          onChange: ({ value }) => (value.trim().length > 60 ? 'Keep it under 60 characters' : undefined),
          onSubmit: ({ value }) => (!value.trim() ? 'Give the folder a name' : undefined),
        }}
      >
        {(field) => (
          <TextField
            label="New folder"
            placeholder="Client work"
            value={field.state.value}
            onBlur={field.handleBlur}
            onChange={field.handleChange}
            error={field.state.meta.errors[0]}
          />
        )}
      </form.Field>
      {(!parents || parents.length > 0) && (
        <form.Field name="parent">
          {(field) => (
            <SelectField
              label="Inside"
              value={field.state.value}
              onChange={field.handleChange}
              options={[
                { value: '', label: 'Top level' },
                ...(parents ?? []).map((p) => ({ value: String(p.id), label: p.name })),
              ]}
            />
          )}
        </form.Field>
      )}
      <form.Field name="color">
        {(field) => <ColorPicker value={field.state.value} onChange={field.handleChange} />}
      </form.Field>
      <form.Subscribe selector={(s) => s.canSubmit}>
        {(ok) => (
          <Button type="submit" disabled={!ok}>
            Add folder
          </Button>
        )}
      </form.Subscribe>
    </form>
  )
}

function ColorPicker({ value, onChange }: { value: FolderColor; onChange: (c: FolderColor) => void }) {
  return (
    <fieldset className="swatches">
      <legend className="sr-only">Colour</legend>
      {FOLDER_COLORS.map((c) => (
        <label key={c} title={c} data-color={c}>
          <input type="radio" name="color" value={c} checked={value === c} onChange={() => onChange(c)} />
          <span className="sr-only">{c}</span>
        </label>
      ))}
    </fieldset>
  )
}
