import { Autocomplete, TextField } from "@mui/material";
import { useMemo } from "react";
import type { RunnerModelOption, RunnerType } from "../api/types";
import { RUNNER_MODEL_PRESETS } from "../constants/models";
import { useRunnerModels } from "../hooks/useRunnerModels";

type Props = {
  runner: RunnerType;
  value: string;
  onChange: (nextModel: string) => void;
  label?: string;
  placeholder?: string;
  fullWidth?: boolean;
  minWidth?: number;
  helperText?: string;
};

const CLI_DEFAULT_OPTION: RunnerModelOption = {
  id: "",
  label: "CLI Default",
  hint: "Runner config",
};

export default function ModelSelector({
  runner,
  value,
  onChange,
  label = "Model",
  placeholder = "CLI Default (or custom)",
  fullWidth = false,
  minWidth = 230,
  helperText,
}: Props) {
  const isMock = runner === "mock";
  const modelsQuery = useRunnerModels();

  const options = useMemo<RunnerModelOption[]>(() => {
    if (isMock) return [];
    const live = modelsQuery.data?.[runner];
    const presets =
      live && live.length > 0 ? live : (RUNNER_MODEL_PRESETS[runner] ?? []);
    return [CLI_DEFAULT_OPTION, ...presets];
  }, [isMock, modelsQuery.data, runner]);

  return (
    <Autocomplete<RunnerModelOption, false, false, true>
      freeSolo
      size="small"
      disabled={isMock}
      options={options}
      value={options.find((opt) => opt.id === value) ?? (value ? value : null)}
      inputValue={isMock ? "" : value}
      onChange={(_e, next) => {
        if (next === null) {
          onChange("");
        } else if (typeof next === "string") {
          onChange(next.trim());
        } else {
          onChange(next.id);
        }
      }}
      onInputChange={(_e, nextInput, reason) => {
        if (reason === "input" || reason === "clear") {
          onChange(nextInput.trim());
        }
      }}
      getOptionLabel={(opt) => (typeof opt === "string" ? opt : opt.id)}
      isOptionEqualToValue={(opt, val) =>
        (typeof opt === "string" ? opt : opt.id) ===
        (typeof val === "string" ? val : val.id)
      }
      filterOptions={(opts, state) => {
        const q = state.inputValue.trim().toLowerCase();
        if (!q) return opts;
        return opts.filter(
          (o) =>
            o.id === "" ||
            o.id.toLowerCase().includes(q) ||
            o.label.toLowerCase().includes(q) ||
            o.hint.toLowerCase().includes(q),
        );
      }}
      slotProps={{
        popper: {
          placement: "bottom-start",
          sx: {
            minWidth: "360px !important",
            width: "max-content !important",
            maxWidth: "min(92vw, 460px)",
          },
        },
        paper: {
          sx: {
            borderRadius: 2.5,
            border: "1px solid #e2e8f0",
            boxShadow: "0 12px 32px rgba(15, 23, 42, 0.14)",
          },
        },
      }}
      renderOption={(props, option) => {
        const { key, ...rest } = props;
        return (
          <li
            key={key}
            {...rest}
            style={{
              ...(rest.style ?? {}),
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: "12px",
              paddingTop: "8px",
              paddingBottom: "8px",
            }}
          >
            <div className="min-w-0 flex-1">
              <div
                className={
                  option.id === ""
                    ? "text-xs font-semibold text-slate-800"
                    : "text-xs font-semibold text-slate-900 truncate"
                }
              >
                {option.label}
              </div>
              {option.id !== "" && option.label !== option.id && (
                <div className="text-[10.5px] font-mono text-slate-400 truncate">
                  {option.id}
                </div>
              )}
            </div>
            <span className="px-2 py-0.5 rounded-md bg-slate-100 text-[10px] font-semibold text-slate-600 shrink-0 whitespace-nowrap">
              {option.hint}
            </span>
          </li>
        );
      }}
      sx={
        fullWidth
          ? { width: "100%" }
          : { width: minWidth, minWidth, flexShrink: 0 }
      }
      fullWidth={fullWidth}
      renderInput={(params) => (
        <TextField
          {...params}
          fullWidth
          label={label}
          placeholder={isMock ? "Mock (no LLM)" : placeholder}
          helperText={helperText}
          slotProps={{
            ...params.slotProps,
            htmlInput: {
              ...params.slotProps.htmlInput,
              style: {
                ...(params.slotProps.htmlInput.style ?? {}),
                fontFamily: value ? "var(--font-mono)" : undefined,
                fontSize: "0.78rem",
              },
            },
          }}
        />
      )}
    />
  );
}
