import { FormControl, InputLabel, MenuItem, Select } from "@mui/material";
import { useMemo } from "react";
import type { RunnerType } from "../api/types";
import {
  EFFORT_LABELS,
  getSupportedEfforts,
  supportsReasoningEffort,
} from "../constants/models";
import { useRunnerModels } from "../hooks/useRunnerModels";

type Props = {
  runner: RunnerType;
  model: string;
  value: string;
  onChange: (nextEffort: string) => void;
  label?: string;
  fullWidth?: boolean;
  minWidth?: number;
};

export default function EffortSelector({
  runner,
  model,
  value,
  onChange,
  label = "Effort",
  fullWidth = false,
  minWidth = 112,
}: Props) {
  const enabled = supportsReasoningEffort(runner);
  const modelsQuery = useRunnerModels();

  const efforts = useMemo(
    () => getSupportedEfforts(runner, model, modelsQuery.data),
    [runner, model, modelsQuery.data],
  );

  const safeValue = enabled && efforts.includes(value) ? value : "";

  return (
    <FormControl
      size="small"
      disabled={!enabled}
      fullWidth={fullWidth}
      sx={fullWidth ? undefined : { minWidth, flexShrink: 0 }}
    >
      <InputLabel shrink>{label}</InputLabel>
      <Select
        label={label}
        displayEmpty
        notched
        value={safeValue}
        onChange={(e) => onChange(e.target.value)}
        renderValue={(selected) =>
          enabled
            ? (EFFORT_LABELS[selected] ?? selected)
            : "N/A"
        }
      >
        <MenuItem value="">Default</MenuItem>
        {efforts.map((eff) => (
          <MenuItem key={eff} value={eff}>
            {EFFORT_LABELS[eff] ?? eff}
          </MenuItem>
        ))}
      </Select>
    </FormControl>
  );
}
