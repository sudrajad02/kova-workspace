import { WarningAmberRounded } from "@mui/icons-material";
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
} from "@mui/material";

type Props = {
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  confirmColor?: "error" | "primary" | "warning";
  loading?: boolean;
  onClose: () => void;
  onConfirm: () => void;
};

export default function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = "Confirm",
  confirmColor = "error",
  loading = false,
  onClose,
  onConfirm,
}: Props) {
  return (
    <Dialog open={open} onClose={loading ? undefined : onClose} maxWidth="xs" fullWidth>
      <DialogTitle className="flex items-center gap-2.5 text-base font-bold text-slate-900">
        <span className="w-8 h-8 rounded-full bg-rose-50 text-rose-600 inline-flex items-center justify-center shrink-0">
          <WarningAmberRounded sx={{ fontSize: 18 }} />
        </span>
        {title}
      </DialogTitle>
      <DialogContent>
        <p className="text-sm text-slate-600 leading-relaxed">{description}</p>
      </DialogContent>
      <DialogActions sx={{ px: 3, pb: 2.5 }}>
        <Button onClick={onClose} disabled={loading}>
          Cancel
        </Button>
        <Button
          variant="contained"
          color={confirmColor}
          disabled={loading}
          onClick={onConfirm}
        >
          {loading ? "Processing..." : confirmLabel}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
