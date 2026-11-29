import { testLabel, type TestSheet } from "@/lib/api";

export default function TestSheetView({ tests }: { tests: TestSheet | null }) {
  const rows = Object.entries(tests ?? {});
  if (!rows.length) return <p className="mute small">No test results recorded.</p>;
  return (
    <div className="table-wrap">
      <table>
        <tbody>
          {rows.map(([k, t]) => (
            <tr key={k}>
              <td>{testLabel(k)}</td>
              <td><span className={`tag ${t?.pass === true ? "ok" : t?.pass === false ? "bad" : ""}`}>{t?.pass === true ? "Pass" : t?.pass === false ? "Fail" : "n/a"}</span></td>
              <td className="mute">{t?.note}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
