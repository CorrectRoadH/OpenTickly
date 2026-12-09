import { create } from "zustand";

type ProjectMemberDialogProject = { id: number; name: string };

type ProjectMemberDialogStore = {
  project: ProjectMemberDialogProject | null;
  open: (project: ProjectMemberDialogProject) => void;
  close: () => void;
};

export const useProjectMemberDialogStore = create<ProjectMemberDialogStore>((set) => ({
  project: null,
  open: (project) => set({ project }),
  close: () => set({ project: null }),
}));

export const openProjectMemberDialog = (project: ProjectMemberDialogProject) =>
  useProjectMemberDialogStore.getState().open(project);
export const closeProjectMemberDialog = () => useProjectMemberDialogStore.getState().close();
