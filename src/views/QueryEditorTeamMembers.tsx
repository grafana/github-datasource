import React, { useState } from 'react';
import { Input } from '@grafana/ui';
import { EditorField, EditorRow } from '@grafana/plugin-ui';
import type { TeamMembersOptions } from '../types/query';
import { LeftColumnWidth, RightColumnWidth } from './QueryEditor';

interface Props extends TeamMembersOptions {
  onChange: (value: TeamMembersOptions) => void;
}

export const QueryEditorTeamMembers = ({ teamSlug = '', onChange }: Props) => {
  const [draft, setDraft] = useState(teamSlug);
  const [previousSlug, setPreviousSlug] = useState(teamSlug);

  if (teamSlug !== previousSlug) {
    setPreviousSlug(teamSlug);
    setDraft(teamSlug);
  }

  return (
    <EditorRow>
      <EditorField label="Team slug" tooltip="The GitHub team's slug (not its display name)." width={LeftColumnWidth}>
        <Input
          aria-label="GitHub team slug"
          value={draft}
          onChange={(event) => setDraft(event.currentTarget.value)}
          onBlur={(event) => {
            const trimmed = event.currentTarget.value.trim();
            setDraft(trimmed);
            if (trimmed !== teamSlug) {
              onChange({ teamSlug: trimmed });
            }
          }}
          width={RightColumnWidth}
        />
      </EditorField>
    </EditorRow>
  );
};
