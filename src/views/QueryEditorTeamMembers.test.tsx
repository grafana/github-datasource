import React, { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { components } from '../components/selectors';
import type { GitHubDataSource } from '../DataSource';
import type { GitHubQuery } from '../types/query';
import QueryEditor from './QueryEditor';
import { QueryEditorTeamMembers } from './QueryEditorTeamMembers';

describe('Team Members query editor', () => {
  it('requires an organization and submits the completed slug without a repository', () => {
    const onChange = jest.fn();
    const onRunQuery = jest.fn();
    const datasource = {} as GitHubDataSource;

    function Editor() {
      const [query, setQuery] = useState<GitHubQuery>({ refId: 'A', queryType: 'Team_Members' });
      return (
        <QueryEditor
          datasource={datasource}
          query={query}
          onChange={(next) => {
            onChange(next);
            setQuery(next);
          }}
          onRunQuery={onRunQuery}
        />
      );
    }

    render(<Editor />);
    expect(screen.queryByLabelText(components.QueryEditor.Repository.input)).not.toBeInTheDocument();
    const owner = screen.getByLabelText(components.QueryEditor.Owner.input);
    const slug = screen.getByRole('textbox', { name: 'GitHub team slug' });

    fireEvent.change(slug, { target: { value: '   ' } });
    fireEvent.blur(slug);
    fireEvent.change(owner, { target: { value: 'grafana' } });
    fireEvent.blur(owner);
    expect(onRunQuery).not.toHaveBeenCalled();
    onChange.mockClear();

    fireEvent.change(slug, { target: { value: ' data-' } });
    fireEvent.change(slug, { target: { value: ' data-sources ' } });
    expect(onChange).not.toHaveBeenCalled();
    expect(onRunQuery).not.toHaveBeenCalled();

    fireEvent.blur(slug);
    expect(slug).toHaveValue('data-sources');
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({ queryType: 'Team_Members', owner: 'grafana', options: { teamSlug: 'data-sources' } })
    );
    expect(onRunQuery).toHaveBeenCalledTimes(1);

    fireEvent.focus(slug);
    fireEvent.blur(slug);
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('syncs an externally updated slug and only emits changes for a new trimmed value', () => {
    const onChange = jest.fn();
    const { rerender } = render(<QueryEditorTeamMembers teamSlug="old-slug" onChange={onChange} />);
    const slug = screen.getByRole('textbox', { name: 'GitHub team slug' });

    fireEvent.change(slug, { target: { value: 'draft-slug' } });
    rerender(<QueryEditorTeamMembers teamSlug="server-slug" onChange={onChange} />);
    expect(slug).toHaveValue('server-slug');

    fireEvent.blur(slug);
    expect(onChange).not.toHaveBeenCalled();

    fireEvent.change(slug, { target: { value: '   ' } });
    fireEvent.blur(slug);
    expect(slug).toHaveValue('');
    expect(onChange).toHaveBeenCalledWith({ teamSlug: '' });
  });
});
