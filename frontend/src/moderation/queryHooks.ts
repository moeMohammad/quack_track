import { useMutation, useQueryClient } from '@tanstack/react-query';
import { createReport, type ReportInput } from './api';

export function useCreateReport() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ReportInput) => createReport(input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}
