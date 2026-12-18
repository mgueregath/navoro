import { useMemo, useRef } from 'react'
import CodeMirror from '@uiw/react-codemirror'
import { sql } from '@codemirror/lang-sql'
import { keymap } from '@codemirror/view'
import { Prec } from '@codemirror/state'
import { useTranslation } from '../i18n'

// schema: { [tableName]: string[] columnNames } — used for autocomplete of
// table/column names on top of @codemirror/lang-sql's built-in SQL keyword
// completion. One dialect (`sql()`) is used for every engine, including
// CQL/Cypher/Flux — an approximation, but close enough to be useful (shared
// keywords, same punctuation/identifier rules) without needing four
// separate language modes.
export default function QueryEditor({ value, onChange, onRun, running, schema }) {
  const { t } = useTranslation()
  // Keep the shortcut bound to the current SQL and execution state.
  const runRef = useRef(onRun)
  runRef.current = onRun
  const extensions = useMemo(
    () => [
      sql({ schema: schema || {}, upperCaseKeywords: true }),
      Prec.highest(
        keymap.of([
          {
            key: 'Mod-Enter',
            run: () => {
              runRef.current()
              return true
            },
          },
        ]),
      ),
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [schema],
  )

  return (
    <div className="sql-editor-wrap">
      <CodeMirror
        value={value}
        height="100%"
        className="sql-editor-cm font-mono"
        placeholder={t('queryEditor.placeholder')}
        basicSetup={{ lineNumbers: true, foldGutter: false, highlightActiveLine: true }}
        extensions={extensions}
        editable={!running}
        onChange={onChange}
      />
    </div>
  )
}
