import React from 'react';
import { Input } from '@grafana/ui';
import { EditorField, EditorRow } from '@grafana/plugin-ui';
import type { TeamMembersOptions } from '../types/query';
import { LeftColumnWidth, RightColumnWidth } from './QueryEditor';

interface Props extends TeamMembersOptions {
  onChange: (value: TeamMembersOptions) => void;
}

export const QueryEditorTeamMembers = ({ teamSlug = '', onChange }: Props) => (
  <EditorRow>
    <EditorField label="Team slug" tooltip="The GitHub team's slug (not its display name)." width={LeftColumnWidth}>
      <Input
        aria-label="GitHub team slug"
        value={teamSlug}
        onChange={(event) => onChange({ teamSlug: event.currentTarget.value })}
        onBlur={(event) => onChange({ teamSlug: event.currentTarget.value.trim() })}
        width={RightColumnWidth}
      />
    </EditorField>
  </EditorRow>
);
